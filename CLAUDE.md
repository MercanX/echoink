# Echoink

Windows için yerel konuşma-yazı (STT), yazı-ses (TTS) ve izinli ses klonlama uygulaması. Ana dil Go; motorlar whisper.cpp ve Chatterbox (çok dilli).

## Mevcut durum
- Belgeler ve klasör iskeleti hazır; kod, `go.mod` ve test yok.
- Sıradaki görev: ECH-001 (proje sahibinin başlatma onayı bekleniyor).

"Devam" denince önce [docs/session-last.md](docs/session-last.md) okunur.

## Belgeler
- [Proje bağlamı](docs/project-context.md)
- [Sistem haritası](docs/system-map.md)
- [Ürün kapsamı ve kabul ölçütleri](docs/product-scope.md)
- [Lab](docs/lab.md)
- [Mimari](docs/architecture/overview.md)
- [Motorlar](docs/architecture/engines.md)
- [CLI](docs/architecture/cli.md)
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

## Doğrulama
Henüz komut yok; ECH-001 ile eklenecek.
