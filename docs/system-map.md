# Sistem haritası

**Henüz kod yoktur.** Klasörler boş iskelettir (`.gitkeep`); "Planlanan görev" sütunu uygulanmış davranışı anlatmaz. Kod eklendikçe satırlar güncellenir.

| Klasör | Planlanan görev | Görev |
|---|---|---|
| `cmd/echoink/` | Tek giriş noktası ve CLI | ECH-001, ECH-006 |
| `internal/core/` | İş kuyruğu, ayarlar, süreç yaşam döngüsü, hata ve iptal | ECH-001 |
| `internal/diag/` | Ortam tanılama (`doctor`) | ECH-001 |
| `internal/lab/` | Deney kaydı, ölçüm, JSON/CSV rapor | ECH-001 – ECH-004 |
| `internal/stt/` | STT sözleşmesi ve whisper.cpp adapter'ı | ECH-002 |
| `internal/tts/` | TTS sözleşmesi ve worker adapter'ı | ECH-003 |
| `workers/chatterbox/` | Python/PyTorch Chatterbox worker | ECH-003 |
| `internal/voice/` | Ses profilleri | ECH-003, ECH-006 |
| `internal/audio/` | Mikrofon kaydı, WAV hazırlama ve oynatma | ECH-002, ECH-005 |
| `internal/winint/` | Kısayol, pano, pencere, tepsi | ECH-005 |
| `locales/` | TR/EN arayüz metinleri | ECH-005 |
| `docs/` | Belgeler ve görevler | - |

Çalışma verisi depoda değil, `%LOCALAPPDATA%/Echoink/` altında tutulacak (taslak; bkz. [veri ve kurulum](architecture/data-and-install.md)).
