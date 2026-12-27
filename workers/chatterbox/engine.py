"""Chatterbox çok dilli motorunu yerel dosyalardan yükler ve çalıştırır."""

import hashlib
import json
import sys
import time
from contextlib import contextmanager
from pathlib import Path

from errors import WorkerError

MANIFEST = Path(__file__).with_name("model.json")
# Parçalar arasına eklenen sessizlik.
CHUNK_GAP_SECONDS = 0.15
# 1000 jetonluk üst sınıra dayanan parça yarıda kesilmiş demektir.
TRUNCATED_SECONDS = 39.9


# Linear, Conv, Embedding ve transformers'ın başlangıç ağırlıklarını dolduran torch.nn.init işlevleri.
RANDOM_INITS = ("_no_grad_uniform_", "_no_grad_normal_", "_no_grad_trunc_normal_", "kaiming_uniform_", "kaiming_normal_")


@contextmanager
def skip_random_init(init):
    """Model kurulurken rastgele başlangıç ağırlığı üretimini atlar; hepsinin üstüne dosyadan yazılır.

    Ağırlık dosyasında olmayan bir tensör başlatılmamış kalırdı. Sabit model revizyonunda yüklenen
    tensörlerin atlamalı ve atlamasız aynı olduğu karşılaştırıldı; model veya torch sürümü değişirse
    karşılaştırma yinelenmelidir.
    """
    originals = {name: getattr(init, name) for name in RANDOM_INITS}
    try:
        for name in RANDOM_INITS:
            setattr(init, name, lambda tensor, *_args, **_kwargs: tensor)
        yield
    finally:
        for name, original in originals.items():
            setattr(init, name, original)


class ChatterboxEngine:
    def __init__(self, model_dir: Path, threads: int = 0):
        self.model_dir = model_dir
        self.threads = threads
        self.manifest = json.loads(MANIFEST.read_text(encoding="utf-8"))
        self.model = None
        self.device = None
        self._builtin_voice = None

    def health(self) -> dict:
        missing = [
            f["name"] for f in self.manifest["files"]
            if not (self.model_dir / f["name"]).is_file()
            or (self.model_dir / f["name"]).stat().st_size != f["size"]
        ]
        return {
            "ready": not missing,
            "loaded": self.model is not None,
            "device": self.device,
            "version": self.manifest["engine_version"],
            "model_revision": self.manifest["revision"],
            "detail": "eksik veya boyutu yanlış dosya: " + ", ".join(missing) if missing else "",
        }

    def _verify_files(self):
        for entry in self.manifest["files"]:
            path = self.model_dir / entry["name"]
            if not path.is_file():
                raise WorkerError("not_ready", f"model dosyası yok: {entry['name']}")
            digest = hashlib.sha256()
            with path.open("rb") as handle:
                while block := handle.read(1 << 22):
                    digest.update(block)
            if digest.hexdigest() != entry["sha256"]:
                raise WorkerError("not_ready", f"model dosyası doğrulanamadı: {entry['name']}")

    def load(self, device: str) -> dict:
        if device not in ("cpu", "cuda"):
            raise WorkerError("usage", "device 'cpu' veya 'cuda' olmalı")
        if self.model is not None:
            if device != self.device:
                raise WorkerError("usage", f"model {self.device} üzerinde yüklü; değiştirmek için worker'ı yeniden başlatın")
            return {"device": self.device, "already_loaded": True}

        started = time.perf_counter()
        import torch

        # Sessizce CPU'ya düşülmez.
        if device == "cuda" and not torch.cuda.is_available():
            raise WorkerError("not_ready", "CUDA istendi ama kullanılamıyor")
        # CPU'da torch varsayılanıyla süreç aralıklı olarak 0xC0000005 ile kapandı; tek iş
        # parçacığında görülmedi. Kök neden bilinmiyor (bkz. docs/architecture/engines.md).
        if self.threads > 0:
            torch.set_num_threads(self.threads)
        elif device == "cpu":
            torch.set_num_threads(1)
        imported = time.perf_counter()
        self._verify_files()
        verified = time.perf_counter()

        # Çince bölütleyici ilk kullanımda ağdan model indirir; Echoink TR/FR/EN/DE kullanır.
        sys.modules["spacy_pkuseg"] = None
        from chatterbox.mtl_tts import ChatterboxMultilingualTTS

        with skip_random_init(torch.nn.init):
            model = ChatterboxMultilingualTTS.from_local(self.model_dir, device, t3_model=self.manifest["t3_model"])
        for part in (model.t3, model.s3gen, model.ve):
            actual = next(part.parameters()).device.type
            if actual != device:
                raise WorkerError("engine", f"model {device} istenirken {actual} üzerinde yüklendi")
        self.model, self.device, self._builtin_voice = model, device, model.conds
        done = time.perf_counter()
        result = {
            "device": device,
            "already_loaded": False,
            "import_seconds": round(imported - started, 3),
            "verify_seconds": round(verified - imported, 3),
            "load_seconds": round(done - verified, 3),
            "torch": torch.__version__,
            "threads": torch.get_num_threads(),
        }
        if device == "cuda":
            result["gpu"] = torch.cuda.get_device_name(0)
        return result

    def synthesize(self, chunks, language, voice_ref, output_path, cancel, progress, seed=None) -> dict:
        """output_path'e PCM16 WAV yazar. İptal, her sinir ağı katmanı çağrısında denetlenir."""
        import numpy as np
        import soundfile
        import torch

        def check(*_):
            if cancel.is_set():
                raise WorkerError("canceled", "üretim iptal edildi")

        model = self.model
        hooks = [m.register_forward_pre_hook(check) for root in (model.t3.tfmr, model.s3gen) for m in root.modules()]
        try:
            if seed is not None:
                torch.manual_seed(seed)
            if self.device == "cuda":
                torch.cuda.reset_peak_memory_stats()
            check()
            # Her istek kendi sesiyle başlar; önceki profil sonraki isteğe taşınmaz.
            model.conds = self._builtin_voice
            if voice_ref:
                try:
                    model.prepare_conditionals(str(voice_ref))
                except WorkerError:
                    raise
                except Exception as error:
                    raise WorkerError("input", f"referans ses işlenemedi ({type(error).__name__})") from error
            elif model.conds is None:
                raise WorkerError("not_ready", "yerleşik ses dosyası (conds.pt) yok")

            gap = np.zeros(int(model.sr * CHUNK_GAP_SECONDS), dtype=np.float32)
            parts = []
            for index, chunk in enumerate(chunks):
                check()
                progress(index + 1, len(chunks))
                wave = model.generate(chunk, language).squeeze(0).numpy()
                if len(wave) >= TRUNCATED_SECONDS * model.sr:
                    raise WorkerError("engine", f"{index + 1}. parça motorun üretim sınırında kesildi")
                if parts:
                    parts.append(gap)
                parts.append(wave)
            check()
            audio = np.clip(np.concatenate(parts), -1.0, 1.0)
            soundfile.write(str(output_path), audio, model.sr, subtype="PCM_16", format="WAV")
            result = {"audio_seconds": round(len(audio) / model.sr, 3), "sample_rate": model.sr}
            if self.device == "cuda":
                result["vram_peak_allocated_mb"] = round(torch.cuda.max_memory_allocated() / 2**20, 1)
                result["vram_peak_reserved_mb"] = round(torch.cuda.max_memory_reserved() / 2**20, 1)
            return result
        finally:
            for hook in hooks:
                hook.remove()
            model.conds = self._builtin_voice
