# ECH-003: Chatterbox worker ve Lab TTS

- Durum: sürüyor. GPU çalışıyor; CPU'da aralıklı çökme açık, izinli ses örneği yok ([sonuçlar](../../lab.md#tts-ölçümü-2026-12-26)). `doing/` klasörüne taşınacak.
- Önce bitmesi gereken: ECH-001
- Kaynak: [Motorlar](../../architecture/engines.md), [Ürün kapsamı](../../product-scope.md), [Lab](../../lab.md)

## Kapsam
- [x] Sürüm, commit, model revizyonu ve bütün bağımlılıkları sabitleme; yeniden kurulabilir Python ortamı (ikinci makinede kurulum NOT RUN)
- [x] Windows'ta CPU ile çalışmanın gerçek kurulumla denenmesi; hata çıkarsa kaydı, PASS sayılmaması (sonuç: PASS değil)
- [x] GPU denemesi yalnız desteklenen donanımda
- [x] Python worker: sağlık, model yükleme, üretim, iptal, kapanış
- [x] TR/FR/EN üretim; uzun metinde sıralı ve kayıpsız parçalama (üretim GPU'da; kelime kaybı ses üzerinden dinlenmedi)
- [ ] İzinli ses örneğiyle profil; aynı profilin yeni metinde yeniden kullanımı
- [x] Süre, RTF, model açılışı, RAM/CPU ve varsa VRAM ölçümü

## Çıkış koşulu
Gerçek Türkçe WAV, profil kullanımı ve CPU/GPU durum raporu var.
