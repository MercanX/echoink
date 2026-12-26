"""Worker'ı gerçek motorla çalıştırıp süre, RTF, RAM, CPU ve VRAM ölçer.

Yalnız cases.json'daki deneme metinlerini kullanır. Çalıştırma:
  <runtime>\\python\\python.exe workers\\chatterbox\\measure.py --device cpu --out <klasör> --cases tr_kisa
"""

import argparse
import ctypes
import json
import os
import queue
import subprocess
import sys
import threading
import time
from ctypes import wintypes
from pathlib import Path

HERE = Path(__file__).resolve().parent


class MemoryCounters(ctypes.Structure):
    _fields_ = [("cb", wintypes.DWORD), ("PageFaultCount", wintypes.DWORD)] + [
        (name, ctypes.c_size_t)
        for name in (
            "PeakWorkingSetSize", "WorkingSetSize", "QuotaPeakPagedPoolUsage", "QuotaPagedPoolUsage",
            "QuotaPeakNonPagedPoolUsage", "QuotaNonPagedPoolUsage", "PagefileUsage", "PeakPagefileUsage",
        )
    ]


def usage(process) -> dict:
    """Worker sürecinin açılışından beri tepe RAM, tepe commit ve CPU süresi (Win32)."""
    handle = wintypes.HANDLE(int(process._handle))
    counters = MemoryCounters(cb=ctypes.sizeof(MemoryCounters))
    ctypes.windll.psapi.GetProcessMemoryInfo(handle, ctypes.byref(counters), counters.cb)
    times = [wintypes.FILETIME() for _ in range(4)]
    ctypes.windll.kernel32.GetProcessTimes(handle, *map(ctypes.byref, times))
    cpu = sum((t.dwHighDateTime << 32 | t.dwLowDateTime) for t in times[2:]) / 1e7
    return {
        "peak_ram_mb": round(counters.PeakWorkingSetSize / 2**20, 1),
        "peak_commit_mb": round(counters.PeakPagefileUsage / 2**20, 1),
        "cpu_seconds": round(cpu, 1),
    }


def gpu_used_mb():
    try:
        out = subprocess.run(
            ["nvidia-smi", "--query-gpu=memory.used", "--format=csv,noheader,nounits"],
            capture_output=True, text=True, timeout=15,
        ).stdout
        return int(out.split()[0])
    except (OSError, ValueError, IndexError, subprocess.TimeoutExpired):
        return None


def listening_ports(pid) -> int:
    out = subprocess.run(["netstat", "-ano"], capture_output=True, text=True, errors="replace").stdout
    return sum(1 for line in out.splitlines() if line.split()[-1:] == [str(pid)])


class Worker:
    def __init__(self, log_path, threads):
        self.log = open(log_path, "w", encoding="utf-8")
        self.process = subprocess.Popen(
            [sys.executable, str(HERE / "worker.py"), "--threads", str(threads)],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=self.log, encoding="utf-8",
        )
        self.messages = queue.Queue()
        threading.Thread(target=self.read, daemon=True).start()
        self.count = 0
        self.peak_gpu = None

    def read(self):
        for line in self.process.stdout:
            self.messages.put(json.loads(line))
        self.messages.put(None)

    def send(self, op, **fields) -> str:
        self.count += 1
        request_id = f"r{self.count}"
        self.process.stdin.write(json.dumps({"id": request_id, "op": op, **fields}, ensure_ascii=False) + "\n")
        self.process.stdin.flush()
        return request_id

    def next(self):
        """Sonraki mesajı bekler; beklerken ekran belleğini örnekler."""
        while True:
            try:
                message = self.messages.get(timeout=1)
                if message is None:
                    raise RuntimeError(f"worker kapandı, çıkış kodu {self.process.wait()}")
                return message
            except queue.Empty:
                used = gpu_used_mb()
                if used is not None:
                    self.peak_gpu = max(used, self.peak_gpu or 0)

    def reply(self, request_id):
        while True:
            message = self.next()
            if message.get("id") == request_id and "ok" in message:
                return message

    def call(self, op, **fields):
        started = time.perf_counter()
        message = self.reply(self.send(op, **fields))
        message["wall_seconds"] = round(time.perf_counter() - started, 3)
        return message


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--device", default="cpu", choices=("cpu", "cuda"))
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--cases", default="all", help="virgülle ayrılmış adlar ya da all")
    parser.add_argument("--warm", type=int, default=0, help="ilk vaka için ek sıcak tekrar sayısı")
    parser.add_argument("--threads", type=int, default=0)
    parser.add_argument("--voice-ref", default="")
    parser.add_argument("--cancel", action="store_true", help="en sonda uzun üretimi iptal etmeyi dene")
    args = parser.parse_args()
    sys.stdout.reconfigure(encoding="utf-8")

    cases = json.loads((HERE / "cases.json").read_text(encoding="utf-8"))
    by_name = {c["name"]: c for c in cases}
    selected = cases if args.cases == "all" else [by_name[n] for n in args.cases.split(",")]
    args.out.mkdir(parents=True, exist_ok=True)
    stamp = time.strftime("%Y%m%d-%H%M%S")
    report = {"device": args.device, "threads": args.threads, "seed": 42, "gpu_used_before_mb": gpu_used_mb(), "runs": []}

    def record(entry):
        report["runs"].append(entry)
        print(json.dumps(entry, ensure_ascii=False), flush=True)

    started = time.perf_counter()
    worker = Worker(args.out / f"{stamp}-{args.device}.stderr.log", args.threads)
    try:
        ready = worker.next()
        record({"step": "start", "seconds": round(time.perf_counter() - started, 3), "event": ready.get("event")})
        record({"step": "health", **worker.call("health")})
        loaded = worker.call("load", device=args.device)
        record({"step": "load", **loaded, **usage(worker.process)})
        if not loaded["ok"]:
            return 1

        def synthesize(case, label):
            path = args.out / f"{label}.wav"
            fields = {"text": case["text"], "language": case["language"], "output": str(path.resolve()), "seed": 42}
            if args.voice_ref:
                fields["voice_ref"] = os.path.abspath(args.voice_ref)
            result = worker.call("synthesize", **fields)
            if result["ok"]:
                result["rtf"] = round(result["elapsed_seconds"] / result["audio_seconds"], 3)
            record({"step": label, "chars": len(case["text"]), **result, **usage(worker.process)})

        for index, case in enumerate(selected):
            synthesize(case, f"{case['name']}_{args.device}")
            if index == 0:
                for run in range(1, args.warm + 1):
                    synthesize(case, f"{case['name']}_{args.device}_sicak{run}")
        record({"step": "ports", "netstat_lines_for_worker": listening_ports(worker.process.pid)})

        if args.cancel:
            path = (args.out / f"iptal_{args.device}.wav").resolve()
            job = worker.send("synthesize", text=by_name["tr_uzun"]["text"], language="tr", output=str(path))
            while worker.next().get("event") != "progress":
                pass
            time.sleep(3)
            cancelled_at = time.perf_counter()
            worker.send("cancel", target=job)
            result = worker.reply(job)
            record({
                "step": "cancel", "ok": result["ok"], "error": result.get("error"),
                "latency_seconds": round(time.perf_counter() - cancelled_at, 3),
                "output_exists": path.exists(), "partial_exists": Path(f"{path}.partial").exists(),
            })
            synthesize(by_name["tr_kisa"], f"iptal_sonrasi_{args.device}")

        closing = time.perf_counter()
        worker.send("shutdown")
        code = worker.process.wait(60)
        record({"step": "shutdown", "exit_code": code, "seconds": round(time.perf_counter() - closing, 3)})
    finally:
        if worker.process.poll() is None:
            worker.process.kill()
        worker.log.close()
        report["gpu_used_peak_mb"] = worker.peak_gpu
        (args.out / f"{stamp}-{args.device}.json").write_text(
            json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps({"gpu_before_mb": report["gpu_used_before_mb"], "gpu_peak_mb": worker.peak_gpu}))


if __name__ == "__main__":
    sys.exit(main())
