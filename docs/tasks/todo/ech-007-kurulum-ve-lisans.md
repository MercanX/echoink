# ECH-007: Kurulum, çevrimdışı paket ve lisans envanteri

- Durum: bekliyor (todo)
- Önce bitmesi gereken: ECH-005, ECH-006
- Kaynak: [Veri ve kurulum](../../architecture/data-and-install.md), [Güvenlik](../../architecture/security.md)

## Kapsam
- [ ] Paketleme yöntemi kararı; tek kurulum paketi ve tek giriş noktası
- [ ] Python/Conda'yı kullanıcıya elle kurdurmama
- [ ] Sürüm manifesti ve SHA-256; kesilen indirmede temiz hata ve yeniden deneme
- [x] Güncelleme ve kaldırmada kullanıcı verisini koruma (2026-12-27, deneme klasöründe)
- [ ] Çevrimdışı kurulum kiti değerlendirmesi
- [ ] Model ve bağımlılık lisans envanteri

## Çıkış koşulu
Temiz Windows ortamında yeniden üretilebilir kurulum yapılabiliyor.

## Ara durum (2026-12-27)
Çıkış koşulu sağlanmadı; işaretsiz maddelerin kanıtı eksik.
- [packaging](../../../packaging/README.md) betikleri (geçici yöntem: ZIP + PowerShell) geliştirme makinesinde denendi; adım sonuçları o belgededir. Okuyarak yapılan incelemenin bulguları düzeltildi (son üçü dahil: deneme planında `ECHOINK_HOME`, geçici program klasörlerinin benzersiz adı, elle değiştirilen motor/model dosyasının yedeklenmesi). Kullanıcı dosyası koruması da okuyarak eklendi (G-19): kaldırma ve güncelleme yalnız değişmemiş dosyaları siler, geçici adlar çalıştırmaya özgüdür. Karar: çalıştırıcı klasörlerinde sahiplik, özet yerine `echoink-files.txt` (boyut + değişme zamanı) ile anlaşılır. Riskler: boyutu ve zamanı aynı kalan değişiklik fark edilmez; `uv-cache` tümden silinir; uzun yol (260 karakter) sınırı denenmedi.
- [Lisans envanteri](../../licenses.md) web okumasıyla dolduruldu; doğrulanmayan satırlar açık, bu yüzden paket ve kit yalnız kendi bilgisayarında kullanım için.
- G-33 (2026-12-27): [başkasına verme durumu](../../licenses.md#başkasına-verme-durumu-2026-12-27) yazıldı: küçük kurulum koşullu verilebilir, çevrimdışı kit verilmemeli. Açık: `licenses\echoink.txt`, `licenses\uv-third-party.txt`, logo hakkı, `conds.pt` sesi. Küçültme adayları [motorlar belgesinde](../../architecture/engines.md).
- Kalan: [deneme planının](../../../packaging/README.md#deneme-planı) NOT RUN parçaları; temiz Windows'ta kurulum ve VC++ gereksinimi; kitle internetsiz kurulum; açık lisans satırları; Echoink'in kendi lisansı.
