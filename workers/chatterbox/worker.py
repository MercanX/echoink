"""Chatterbox worker'ı: stdin/stdout üzerinden satır başına bir JSON mesajı.

Protokol README.md'dedir. Ağa bağlanmaz, port açmaz; metin içeriğini günlüğe yazmaz.
"""

import argparse
import json
import os
import queue
import site
import socket
import sys
import threading
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))

from chunking import split_text  # noqa: E402
from errors import WorkerError  # noqa: E402

PROTOCOL = 1
LANGUAGES = ("tr", "fr", "en", "de")
MAX_TEXT_CHARS = 20_000


class Server:
    """Bir iş parçacığı satırları okur (iptal üretim sürerken de ulaşsın diye),
    ana iş parçacığı işleri sırayla yürütür."""

    def __init__(self, engine, reader, writer):
        self.engine = engine
        self.reader = reader
        self.writer = writer
        self.jobs: queue.Queue = queue.Queue()
        self.pending: dict[str, threading.Event] = {}
        self.lock = threading.Lock()

    def send(self, message: dict):
        with self.lock:
            self.writer.write(json.dumps(message, ensure_ascii=False) + "\n")
            self.writer.flush()

    def fail(self, request_id, kind: str, message: str):
        self.send({"id": request_id, "ok": False, "error": {"kind": kind, "message": message}})

    def read(self):
        try:
            for line in self.reader:
                if line.strip() and self.accept(line) == "shutdown":
                    return
        except Exception as error:  # bozuk UTF-8 veya kopan boru
            print(f"stdin okunamadı: {type(error).__name__}", file=sys.stderr)
        # stdin kapandı: ana süreç gitti, süren iş boşuna sürmesin.
        self.cancel_all()
        self.jobs.put(None)

    def accept(self, line: str):
        try:
            request = json.loads(line)
            request_id, op = request["id"], request["op"]
            if not isinstance(request_id, str) or not request_id:
                raise ValueError
        except (ValueError, KeyError, TypeError):
            self.fail(None, "usage", "geçersiz istek satırı")
            return None
        if op == "cancel":
            with self.lock:
                event = self.pending.get(request.get("target"))
            if event:
                event.set()
            self.send({"id": request_id, "ok": True, "found": event is not None})
            return op
        cancel = threading.Event()
        with self.lock:
            duplicate = request_id in self.pending
            if not duplicate:
                self.pending[request_id] = cancel
        if duplicate:
            self.fail(request_id, "usage", "bu kimlikle bekleyen bir istek var")
            return None
        if op == "shutdown":
            self.cancel_all(except_id=request_id)
        self.jobs.put((request_id, op, request, cancel))
        return op

    def cancel_all(self, except_id=None):
        with self.lock:
            for request_id, event in self.pending.items():
                if request_id != except_id:
                    event.set()

    def run(self):
        threading.Thread(target=self.read, daemon=True).start()
        while job := self.jobs.get():
            request_id, op, request, cancel = job
            try:
                if cancel.is_set():
                    raise WorkerError("canceled", "istek başlamadan iptal edildi")
                result = self.handle(request_id, op, request, cancel)
                self.send({"id": request_id, "ok": True, **result})
            except WorkerError as error:
                self.fail(request_id, error.kind, str(error))
            except MemoryError:
                self.fail(request_id, "engine", "bellek yetmedi")
            except Exception as error:
                # İleti metin içeriği taşıyabilir; yalnız tür bildirilir.
                oom = "out of memory" in str(error).lower()
                self.fail(request_id, "engine", "bellek yetmedi" if oom else f"motor hatası ({type(error).__name__})")
                print_location(error)
            finally:
                with self.lock:
                    self.pending.pop(request_id, None)
            if op == "shutdown":
                return

    def handle(self, request_id, op, request, cancel) -> dict:
        if op == "health":
            return self.engine.health()
        if op == "load":
            return self.engine.load(request.get("device", "cpu"))
        if op == "synthesize":
            return self.synthesize(request_id, request, cancel)
        if op == "shutdown":
            return {}
        raise WorkerError("usage", "bilinmeyen işlem")

    def synthesize(self, request_id, request, cancel) -> dict:
        started = time.perf_counter()
        text, language = request.get("text"), request.get("language")
        output, voice_ref = request.get("output"), request.get("voice_ref") or ""
        seed = request.get("seed")
        if not isinstance(text, str) or not any(c.isalnum() for c in text):
            raise WorkerError("input", "metin boş")
        if len(text) > MAX_TEXT_CHARS:
            raise WorkerError("input", f"metin {MAX_TEXT_CHARS} karakterden uzun")
        if language not in LANGUAGES:
            raise WorkerError("usage", "language 'tr', 'fr', 'en' veya 'de' olmalı")
        if seed is not None and not isinstance(seed, int):
            raise WorkerError("usage", "seed tam sayı olmalı")
        if not isinstance(output, str) or not os.path.isabs(output) or not output.lower().endswith(".wav"):
            raise WorkerError("usage", "output .wav uzantılı tam yol olmalı")
        if not os.path.isdir(os.path.dirname(output)):
            raise WorkerError("input", "output klasörü yok")
        if voice_ref and (not isinstance(voice_ref, str) or not os.path.isabs(voice_ref) or not os.path.isfile(voice_ref)):
            raise WorkerError("input", "voice_ref var olan bir dosyanın tam yolu olmalı")

        if not self.engine.health()["loaded"]:
            raise WorkerError("not_ready", "model yüklü değil; önce load gönderin")

        chunks = split_text(text, language=language)
        partial = output + ".partial"

        def progress(chunk, total):
            self.send({"event": "progress", "id": request_id, "chunk": chunk, "chunks": total})

        try:
            result = self.engine.synthesize(chunks, language, voice_ref, partial, cancel, progress, seed)
            if cancel.is_set():
                raise WorkerError("canceled", "üretim iptal edildi")
            os.replace(partial, output)
        finally:
            if os.path.exists(partial):
                os.remove(partial)
        elapsed = time.perf_counter() - started
        return {"output": output, "chunks": len(chunks), "elapsed_seconds": round(elapsed, 3), **result}


def print_location(error: Exception):
    """Hatanın yerini stderr'e yazar; ileti ve değişken içerikleri yazılmaz."""
    trace = error.__traceback__
    while trace:
        code = trace.tb_frame.f_code
        print(f"  {code.co_filename}:{trace.tb_lineno} {code.co_name}", file=sys.stderr)
        trace = trace.tb_next
    print(type(error).__name__, file=sys.stderr, flush=True)


def take_stdio():
    """Protokol borularını ayırır: kitaplık çıktıları stderr'e gider, stdin NUL olur.

    Windows'ta stdin borusu okunurken DLL yüklemek kilitlenebildiği için
    standart tutamaç da borudan ayrılır.
    """
    reader = os.fdopen(os.dup(0), "r", encoding="utf-8", newline="\n")
    writer = os.fdopen(os.dup(1), "w", encoding="utf-8", newline="\n")
    null = os.open(os.devnull, os.O_RDONLY)
    os.dup2(null, 0)
    os.close(null)
    os.dup2(2, 1)
    sys.stdin = open(os.devnull, encoding="utf-8")
    sys.stdout = sys.stderr
    return reader, writer


def block_network():
    """Worker yalnız yerel dosyayla çalışır; bir kitaplık ağa çıkmaya kalkarsa hata alır."""

    def refuse(*_args, **_kwargs):
        raise OSError("Echoink worker'ında ağ erişimi kapalı")

    socket.socket.connect = refuse
    socket.socket.connect_ex = refuse
    socket.getaddrinfo = refuse


def default_model_dir() -> Path:
    home = os.environ.get("ECHOINK_HOME") or os.path.join(os.environ.get("LOCALAPPDATA", ""), "Echoink")
    revision = json.loads((HERE / "model.json").read_text(encoding="utf-8"))["revision"]
    return Path(home) / "models" / "chatterbox" / revision


def main():
    parser = argparse.ArgumentParser(description="Echoink Chatterbox worker")
    parser.add_argument("--model-dir", type=Path, default=None)
    parser.add_argument("--threads", type=int, default=0, help="torch iş parçacığı; 0 = CPU'da 1, GPU'da torch varsayılanı")
    args = parser.parse_args()

    reader, writer = take_stdio()
    os.environ.update(HF_HUB_OFFLINE="1", TRANSFORMERS_OFFLINE="1", HF_HUB_DISABLE_TELEMETRY="1", TQDM_DISABLE="1")
    sys.stderr.reconfigure(encoding="utf-8", errors="replace")
    block_network()
    # Paketler çalıştırıcının yanındaki site-packages'tadır: <runtime>\python, <runtime>\site-packages
    packages = Path(sys.executable).resolve().parent.parent / "site-packages"
    if packages.is_dir():
        site.addsitedir(str(packages))

    from engine import ChatterboxEngine

    server = Server(ChatterboxEngine(args.model_dir or default_model_dir(), args.threads), reader, writer)
    server.send({"event": "ready", "protocol": PROTOCOL, "pid": os.getpid()})
    server.run()


if __name__ == "__main__":
    main()
