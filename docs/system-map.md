# Sistem haritası

"Planlı" satırlar boş iskelettir (`.gitkeep`). Kod eklendikçe satırlar güncellenir.

| Klasör | İçerik | Görev | Durum |
|---|---|---|---|
| `cmd/echoink/` | Tek giriş noktası ve CLI (`doctor`, `lab stt`, `lab export`) | ECH-001, ECH-006 | var; ürün komutları planlı |
| `internal/core/` | İş kuyruğu, süreç yaşam döngüsü, hata, iptal, veri klasörü, ölçüm değeri | ECH-001 | var; ayarlar planlı |
| `internal/diag/` | Ortam tanılama (`doctor`) | ECH-001 | var |
| `internal/lab/` | Deney kaydı, ölçüm, WER/CER, JSON/CSV rapor | ECH-001 – ECH-004 | STT var; TTS planlı |
| `internal/stt/` | STT sözleşmesi, whisper.cpp adapter'ı, dosya sabitleme (`manifest.json`) | ECH-002 | var; Türkçe ve mikrofon denenmedi |
| `internal/tts/` | TTS sözleşmesi ve worker adapter'ı | ECH-003 | yalnız sözleşme |
| `workers/chatterbox/` | Python/PyTorch Chatterbox worker | ECH-003 | planlı |
| `internal/voice/` | Ses profilleri | ECH-003, ECH-006 | planlı |
| `internal/audio/` | Mikrofon kaydı, WAV hazırlama ve oynatma | ECH-002, ECH-005 | kayıt ve WAV var; oynatma planlı |
| `internal/winint/` | Kısayol, pano, pencere, tepsi | ECH-005 | planlı |
| `locales/` | TR/EN arayüz metinleri | ECH-005 | planlı |
| `docs/` | Belgeler ve görevler | - | var |

Çalışma verisi depoda değil, `%LOCALAPPDATA%/Echoink/` altında tutulur (`ECHOINK_HOME` ile değiştirilebilir; bkz. [veri ve kurulum](architecture/data-and-install.md)).
