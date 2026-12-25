# ECH-003: Chatterbox worker ve Lab TTS

- Durum: bekliyor (todo)
- Önce bitmesi gereken: ECH-001
- Kaynak: [Motorlar](../../architecture/engines.md), [Ürün kapsamı](../../product-scope.md), [Lab](../../lab.md)

## Kapsam
- [ ] Sürüm, commit, model revizyonu ve bütün bağımlılıkları sabitleme; yeniden kurulabilir Python ortamı
- [ ] Windows'ta CPU ile çalışmanın gerçek kurulumla denenmesi; hata çıkarsa kaydı, PASS sayılmaması
- [ ] GPU denemesi yalnız desteklenen donanımda
- [ ] Python worker: sağlık, model yükleme, üretim, iptal, kapanış
- [ ] TR/FR/EN üretim; uzun metinde sıralı ve kayıpsız parçalama
- [ ] İzinli ses örneğiyle profil; aynı profilin yeni metinde yeniden kullanımı
- [ ] Süre, RTF, model açılışı, RAM/CPU ve varsa VRAM ölçümü

## Çıkış koşulu
Gerçek Türkçe WAV, profil kullanımı ve CPU/GPU durum raporu var.
