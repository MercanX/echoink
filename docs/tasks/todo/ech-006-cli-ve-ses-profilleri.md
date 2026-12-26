# ECH-006: CLI, ses profilleri ve diğer proje entegrasyonu

- Durum: sürüyor (doing)
- Önce bitmesi gereken: ECH-004 (beklenmeden başlatıldı; varsayılan modeller geçici)
- Kaynak: [Ürün kapsamı](../../product-scope.md), [CLI](../../architecture/cli.md)

## Kapsam
- [x] `stt`, `tts`, `voice`, `engines`, `models` komutları
- [x] Dosya ve stdin girdisi, UTF-8, boşluklu yollar, JSON çıktı
- [ ] Profil ekleme, dinleme, yeniden adlandırma, silme; izin onayı (yazıldı; hoparlörden dinleme ve gerçek ses örneği NOT RUN)
- [x] Bozuk ayar dosyası, yarım kalan ekleme, iptal ve kapanış yolları (taklit worker ile sınandı; gerçek motorla NOT RUN)
- [ ] Mikrofon seçimi, model kurma, iş parçacığı ayarı, İngilizceye çeviri, seed, pano, kodlu hatalar, Lab özeti (yazıldı ve taklitlerle sınandı; gerçek mikrofon, indirme, pano ve motorla NOT RUN)
- [x] Çökmeden kalan geçici sesin açılışta silinmesi, model durum kodları, bozuk Lab kaydının listeyi engellememesi (taklit süreçlerle sınandı)
- [ ] Türkçe harfli kelime ipuçları (motorun desteklediği yol doğrulanmadı; bugün atlanıp uyarı yazılıyor)
- [ ] Uygulama açıkken isteği arka plan sürecine iletme (CLI ve sunucu paketi yazıldı, gerçek boru ve taklit servisle sınandı; masaüstüne bağlanması açık, gerçek uygulama ve motorla NOT RUN)
- [ ] Ekran kilidi, uyku ve oturum değişiminde CLI kaydının iptali (yazıldı, taklitle sınandı; gerçek kilit, uyku ve mikrofonla NOT RUN)
- [x] `temp` klasöründe yarım kalan yazımların açılışta silinmesi
- [x] Uygulama kapalıyken motoru kontrollü başlatıp kapatma
- [x] Yerel API/IPC gerekip gerekmediğinin değerlendirilmesi ([karar](../../project-decisions.md#2026-12-26--cli-açık-uygulamaya-named-pipe-ile-bağlanır-ech-006))
- [x] Diğer projeler için [kullanım belgesi](../../architecture/cli.md#başka-programdan-kullanım)

## Çıkış koşulu
Belgelenmiş CLI ve izinli profil akışı var.
