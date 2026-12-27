"""Parçalama ve protokol testleri. Model yüklemez; motor yerine taklit kullanır.

Taklit sonuçları gerçek Chatterbox sonucu sayılmaz.
Çalıştırma: <runtime>\\python\\python.exe workers\\chatterbox\\tests\\test_worker.py
"""

import io
import json
import os
import queue
import sys
import tempfile
import threading
import types
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from chunking import split_text  # noqa: E402
from engine import RANDOM_INITS, skip_random_init  # noqa: E402
from errors import WorkerError  # noqa: E402
from worker import Server  # noqa: E402


class SplitTextTest(unittest.TestCase):
    def check(self, text, max_chars):
        chunks = split_text(text, max_chars)
        self.assertEqual(" ".join(chunks).split(), text.split())
        for chunk in chunks:
            self.assertTrue(len(chunk) <= max_chars or " " not in chunk, chunk)
        return chunks

    def test_short_text_is_one_chunk(self):
        self.assertEqual(self.check("Merhaba dünya.", 250), ["Merhaba dünya."])

    def test_splits_on_sentences(self):
        self.assertEqual(
            self.check("Bir iki üç. Dört beş altı! Yedi?", 16),
            ["Bir iki üç.", "Dört beş altı!", "Yedi?"],
        )

    def test_numbers_and_dates_stay_together(self):
        chunks = self.check("Toplantı 29.10.2026 günü saat 14.30'da. Ücret 3,5 TL oldu.", 40)
        self.assertIn("29.10.2026", chunks[0])
        self.assertTrue(any("3,5" in c for c in chunks))

    def test_long_sentence_keeps_every_word_in_order(self):
        text = ", ".join(f"kelime{i} ve diğeri" for i in range(200)) + " " + "a" * 400 + " son"
        self.assertGreater(len(self.check(text, 80)), 10)

    def test_german_ordinals_and_abbreviations_stay_together(self):
        for first, second in (("Wir treffen uns am 29.", "Oktober."), ("Obst, z.", "B. Äpfel."), ("Das fragt Dr.", "Groß.")):
            text = f"Schöne Grüße. {first} {second}"
            chunks = split_text(text, len(first) + len(second) + 1, "de")
            self.assertEqual(chunks, ["Schöne Grüße.", f"{first} {second}"])

    def test_german_year_ends_a_sentence(self):
        self.assertEqual(split_text("Es war 2026. Dann kam mehr.", 16, "de"), ["Es war 2026.", "Dann kam mehr."])

    def test_whitespace_only(self):
        self.assertEqual(split_text("  \n "), [])


class SkipRandomInitTest(unittest.TestCase):
    def test_skips_inside_and_restores_even_on_error(self):
        def original(tensor, *args):
            return "dolduruldu"

        init = types.SimpleNamespace(**{name: original for name in RANDOM_INITS})
        with self.assertRaises(RuntimeError):
            with skip_random_init(init):
                for name in RANDOM_INITS:
                    self.assertEqual(getattr(init, name)("tensor", 0, 1), "tensor")
                raise RuntimeError("yükleme hatası")
        for name in RANDOM_INITS:
            self.assertIs(getattr(init, name), original)


class FakeEngine:
    def __init__(self, block=False, fail=None):
        self.block, self.fail = block, fail
        self.started = threading.Event()

    def health(self):
        return {"ready": True, "loaded": True}

    def load(self, device):
        return {"device": device}

    def synthesize(self, chunks, language, voice_ref, output_path, cancel, progress, seed=None):
        Path(output_path).write_bytes(b"yarim")
        self.started.set()
        if self.fail:
            raise self.fail
        if self.block:
            cancel.wait(5)
        if cancel.is_set():
            raise WorkerError("canceled", "üretim iptal edildi")
        return {"audio_seconds": 1.0}


class Lines:
    """Sunucunun okuduğu satırları testin istediği anda besler."""

    def __init__(self):
        self.lines = queue.Queue()

    def put(self, **message):
        self.lines.put(json.dumps(message) + "\n")

    def close(self):
        self.lines.put(None)

    def __iter__(self):
        return iter(self.lines.get, None)


class ServerTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.dir.cleanup)
        self.output = os.path.join(self.dir.name, "ses.wav")

    def start(self, engine):
        self.input, self.writer = Lines(), io.StringIO()
        self.server = Server(engine, self.input, self.writer)
        self.thread = threading.Thread(target=self.server.run, daemon=True)
        self.thread.start()

    def finish(self):
        self.thread.join(5)
        self.assertFalse(self.thread.is_alive())
        return {m["id"]: m for m in map(json.loads, self.writer.getvalue().splitlines()) if "ok" in m}

    def synthesize(self, request_id="s", **changes):
        request = {"id": request_id, "op": "synthesize", "text": "Merhaba.", "language": "tr", "output": self.output}
        self.input.put(**{**request, **changes})

    def test_success_replaces_partial(self):
        self.start(FakeEngine())
        self.synthesize()
        self.input.put(id="q", op="shutdown")
        replies = self.finish()
        # shutdown bekleyen işi iptal eder; bu yüzden üretim sonucu iki türlü olabilir.
        if replies["s"]["ok"]:
            self.assertEqual(replies["s"]["chunks"], 1)
            self.assertTrue(os.path.exists(self.output))
        else:
            self.assertEqual(replies["s"]["error"]["kind"], "canceled")
        self.assertFalse(os.path.exists(self.output + ".partial"))

    def test_german_is_accepted(self):
        self.start(FakeEngine())
        self.synthesize(language="de", text="Schöne Grüße.")
        while '"s"' not in self.writer.getvalue():
            self.thread.join(0.01)
        self.input.close()
        self.assertTrue(self.finish()["s"]["ok"])

    def test_cancel_running_job_leaves_no_file(self):
        engine = FakeEngine(block=True)
        self.start(engine)
        self.synthesize()
        self.assertTrue(engine.started.wait(5))
        self.input.put(id="c", op="cancel", target="s")
        self.input.put(id="h", op="health")
        self.input.close()
        replies = self.finish()
        self.assertTrue(replies["c"]["found"])
        self.assertEqual(replies["s"]["error"]["kind"], "canceled")
        self.assertEqual(os.listdir(self.dir.name), [])

    def test_stdin_close_cancels_running_job(self):
        engine = FakeEngine(block=True)
        self.start(engine)
        self.synthesize()
        self.assertTrue(engine.started.wait(5))
        self.input.close()
        self.assertEqual(self.finish()["s"]["error"]["kind"], "canceled")

    def test_engine_error_hides_message_and_removes_partial(self):
        self.start(FakeEngine(fail=RuntimeError("Merhaba.")))
        self.synthesize()
        self.input.put(id="h", op="health")
        while '"h"' not in self.writer.getvalue():
            self.thread.join(0.01)
        self.input.close()
        replies = self.finish()
        self.assertEqual(replies["s"]["error"], {"kind": "engine", "message": "motor hatası (RuntimeError)"})
        self.assertTrue(replies["h"]["ok"])
        self.assertEqual(os.listdir(self.dir.name), [])

    def test_bad_requests(self):
        self.start(FakeEngine())
        self.input.lines.put("bozuk\n")
        self.synthesize("empty", text=" ... ")
        self.synthesize("lang", language="es")
        self.synthesize("relative", output="ses.wav")
        self.synthesize("ref", voice_ref=os.path.join(self.dir.name, "yok.wav"))
        self.input.put(id="x", op="bilinmeyen")
        while '"x"' not in self.writer.getvalue():
            self.thread.join(0.01)
        self.input.close()
        replies = self.finish()
        kinds = {key: value["error"]["kind"] for key, value in replies.items()}
        self.assertEqual(
            kinds,
            {None: "usage", "empty": "input", "lang": "usage", "relative": "usage", "ref": "input", "x": "usage"},
        )


if __name__ == "__main__":
    unittest.main()
