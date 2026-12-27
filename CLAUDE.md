# Echoink

Windows için yerel konuşma-yazı (STT), yazı-ses (TTS) ve izinli ses klonlama uygulaması. Ana dil Go; motorlar whisper.cpp ve Chatterbox (çok dilli).

## Mevcut durum
- ECH-001 bitti: Go çekirdek, `doctor` ve Lab iskeleti çalışıyor.
- ECH-002 sürüyor: whisper.cpp ve dokuz model gerçek motorla çalışıyor ve ölçüldü; gerçek mikrofonla Türkçe dikte çalıştı, doğruluk (WER/CER) NOT RUN.
- ECH-003 sürüyor: Chatterbox worker'ı RTX 2060'ta TR/FR/EN ses üretti; CPU'da aralıklı çökme var, izinli ses örneğiyle profil NOT RUN.
- ECH-005 sürüyor: Windows masaüstü uygulamasında kısayol, dikte, seslendirme, Not Defteri'ne yapıştırma, kilit ve uyku gerçek kullanımda çalıştı; diğer uygulamalar, çıkışta süreç kalmaması ve arayüz dili değişimi NOT RUN.
- ECH-006 sürüyor: CLI komutları, ses profilleri ve ortak servis (`internal/app`) çalışıyor; açık uygulamaya iletme (IPC) masaüstüne bağlandı ve taklitle test edildi, gerçek uygulamayla NOT RUN.
- ECH-007 sürüyor: kurulum, güncelleme, kit ve kaldırma betikleri geliştirme makinesinde denendi; temiz ve internetsiz makine NOT RUN, lisans satırları açık.

"Devam" denince önce [docs/session-last.md](docs/session-last.md) okunur.

## Belgeler
- [Proje bağlamı](docs/project-context.md)
- [Sistem haritası](docs/system-map.md)
- [Ürün kapsamı ve kabul ölçütleri](docs/product-scope.md)
- [Lab](docs/lab.md)
- [Mimari](docs/architecture/overview.md)
- [Motorlar](docs/architecture/engines.md)
- [CLI](docs/architecture/cli.md)
- [Masaüstü](docs/architecture/desktop.md)
- [Veri, kurulum ve dağıtım](docs/architecture/data-and-install.md)
- [Güvenlik ve gizlilik](docs/architecture/security.md)
- [Karar kaydı](docs/project-decisions.md)
- [Son oturum](docs/session-last.md)
- [Değişiklik kaydı](docs/changelog.md)
- [Görevler](docs/tasks/README.md)

## Projeye özgü kurallar
- Onaylı iki motor (whisper.cpp, Chatterbox) proje sahibinin kararı olmadan değiştirilmez.
- Sahte veri, simülasyon veya dummy sonuç kullanılmaz. Ölçülmeyen "NOT RUN", araçla alınamayan "N/A" yazılır.
- Lab sonucu görülmeden hız, bellek veya kalite iddiası ve kabul eşiği yazılmaz.
- Motorlar ayrı süreçte çalışır; dış girdi kabuk komutu olarak çalıştırılmaz, argümanlar ayrı verilir.
- Mikrofon yalnız açık kullanıcı işlemiyle açılır. Otomatik Enter varsayılan kapalıdır.
- Buluta otomatik geri düşülmez; hiçbir port varsayılan olarak ağa açılmaz.
- Ses örnekleri, transkriptler ve modeller depoya veya ZIP'e girmez; içerik günlüğe yazılmaz.
- Yeni bağımlılığın gerekçesi, sürümü ve lisansı karar kaydına yazılır.
- Kanıtlanmış bulgu ile tahmin ve öneri ayrı yazılır; çalıştırılmayan kontroller raporda belirtilir.
- Görevler proje sahibinin onayıyla başlar; her görev tek ve açık kapsamla yürütülür. Yayınlama ayrıca yetki ister.
- Çalışma tercihi: işler küçük parçalara bölünmez, büyük ve bütün görevler halinde verilir; ayrı kontrol ve test görevi her işte değil yalnız önemli veya riskli işlerde açılır; kontrolde çıkan küçük eksikler sonraki görevle birlikte verilir; güvenliği etkileyen veya sonraki işi engelleyen hata bekletilmez. Geliştiricinin kendi testlerini çalıştırması bundan bağımsız olarak sürer.

## Doğrulama
```powershell
go build -o bin/echoink.exe ./cmd/echoink
go build -ldflags "-H windowsgui" -o bin/echoink-desktop.exe ./cmd/echoink-desktop
go vet ./...
go test ./...
```

Testler mikrofonu açmaz; motor yerine taklit süreç kullanır, gerçek whisper.cpp sonucu sayılmaz.

Chatterbox worker testleri (gerçek motor yüklenmez; kurulum: [worker README](workers/chatterbox/README.md)):
```powershell
& "$env:LOCALAPPDATA\Echoink\runtimes\chatterbox\python\python.exe" workers\chatterbox\tests\test_worker.py
```

Kurulu motorla isteğe bağlı test (konuşma içeren bir WAV gerekir; verilmezse atlanır):
```powershell
go test -count=1 -run TestRealEngine -v ./internal/stt -args -real-wav "C:\yol\konusma.wav"
```

Kurulu Chatterbox ve CUDA ile isteğe bağlı üretim ve iptal testi (verilmezse atlanır):
```powershell
go test -count=1 -run TestRealCUDA -v ./internal/tts -args -real-cuda
```
