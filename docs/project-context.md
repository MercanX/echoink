# Proje bağlamı

Kısa özet. Ayrıntılı kapsam ve kabul ölçütleri: [product-scope.md](product-scope.md).

## Amaç
Kullanıcı, VS Code ve Codex gibi uygulamalarda uzun metni klavye yerine konuşarak girebilsin; kendi ses profiliyle metinleri ses dosyasına çevirebilsin; diğer yazılımları bu özellikleri CLI üzerinden kullanabilsin. Echoink sohbet botu veya genel yapay zekâ asistanı değildir.

## Kapsam (hedef; hiçbiri henüz uygulanmadı)
| Alan | Hedef |
|---|---|
| STT | Mikrofon veya dosyadan TR/FR/EN/DE metin; bas-konuş ve başlat/durdur; önizleme veya otomatik yapıştırma |
| TTS | UTF-8 metinden WAV; uzun metinde sıralı ve kayıpsız parçalama |
| Ses profili | Kullanıcının kendi sesi veya açık izinli ses; ekleme, dinleme, adlandırma, silme |
| Masaüstü | Sistem tepsisi, genel kısayollar, ayarlar, durum göstergesi |
| Metin aktarımı | Odaktaki uygulamaya Unicode metin; hedef pencere doğrulaması, pano koruması |
| CLI | Diğer projeler için temel entegrasyon yolu, JSON çıktı seçeneği |
| Lab | Motorların gerçek bilgisayarda ölçülmesi; ilk geliştirme aşaması |

## İlk sürüm dışında
Uzak sunucu erişimi, Linux/VPS dağıtımı, zorunlu bulut hesabı. Canlı kısmi transkripsiyon ve MP3 ancak ayrı değerlendirmeyle eklenir.

## Teknoloji
- Go çekirdek; whisper.cpp ayrı yerel süreç; Chatterbox ayrı Python/PyTorch worker.
- İlk hedef Windows 10/11 x64; uyumluluk Lab'de doğrulanacak.
- Kod ve arayüz için TR/EN dil dosyaları önerilir.

## Bilinen riskler
- Chatterbox'ın resmî bakımı durdurulmuş; sürüm, commit, model ve bağımlılıklar sabitlenmeli.
- Chatterbox'ın Windows'ta CPU/GPU ile çalışması doğrulanmadı.
- Asgari donanım, gecikme ve ses kalitesi bilinmiyor.
- Farklı yetki düzeyindeki pencereler, korumalı alanlar ve bazı terminaller metin aktarımını engelleyebilir.
