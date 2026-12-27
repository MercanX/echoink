# Sistem haritası

Kod eklendikçe satırlar güncellenir. "Var" yalnız kodun yazıldığını söyler; denenmeyenler [son oturumdadır](session-last.md).

| Klasör | İçerik | Görev | Durum |
|---|---|---|---|
| `cmd/echoink/` | CLI giriş noktası; komutlar: [CLI](architecture/cli.md) | ECH-001, ECH-006 | var |
| `cmd/echoink-desktop/` | Masaüstü giriş noktası | ECH-005 | var |
| `cmd/echoink-setup/` | Tek dosyalık kurulum programı; paketi `packaging/build-setup.ps1` gömer | ECH-007 | var |
| `internal/app/` | CLI ve masaüstünün ortak servisi | ECH-006 | var |
| `internal/ipc/` | CLI işini açık uygulamaya ileten named pipe | ECH-006 | var; gerçek uygulamayla denenmedi |
| `internal/config/` | Ortak ayarlar ve kelime listesi | ECH-006 | var |
| `internal/desktop/` | Pencere, dikte akışı, masaüstü ayarları ([Masaüstü](architecture/desktop.md)) | ECH-005 | var; ilk gerçek deneme yapıldı |
| `internal/core/` | İş kuyruğu, süreç yaşam döngüsü, hata, iptal, veri klasörü, ölçüm değeri | ECH-001 | var |
| `internal/diag/` | Ortam tanılama (`doctor`) | ECH-001 | var |
| `internal/lab/` | Deney kaydı, ölçüm, WER/CER, JSON/CSV rapor | ECH-001 – ECH-004 | STT ve TTS var |
| `internal/stt/` | STT sözleşmesi, whisper.cpp adapter'ı, dosya sabitleme (`manifest.json`) | ECH-002 | var; Türkçe doğruluk ölçülmedi |
| `internal/tts/` | TTS sözleşmesi ve worker adapter'ı | ECH-003 | var |
| `workers/chatterbox/` | Python/PyTorch Chatterbox worker | ECH-003 | var; CPU'da aralıklı çökme açık |
| `internal/voice/` | Ses profilleri | ECH-003, ECH-006 | var; izinli sesle denenmedi |
| `internal/audio/` | Mikrofon kaydı, WAV hazırlama ve oynatma | ECH-002, ECH-005 | var; mikrofon değiştirme ve çıkarma denenmedi |
| `internal/winint/` | Kısayol, pano, pencere, tepsi, açılışta başlatma | ECH-005 | var; kısayol ve Not Defteri'ne yapıştırma denendi |
| `locales/` | TR/EN arayüz metinleri | ECH-005 | var |
| `packaging/` | Kurulum ve paketleme betikleri | ECH-007 | sürüyor; betikler çalıştırılmadı |
| `docs/` | Belgeler ve görevler | - | var |

Çalışma verisi depoda değil, `%LOCALAPPDATA%/Echoink/` altında tutulur (`ECHOINK_HOME` ile değiştirilebilir; bkz. [veri ve kurulum](architecture/data-and-install.md)).
