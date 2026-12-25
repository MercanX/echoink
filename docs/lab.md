# Echoink Lab

Durum: planlanan tasarım; henüz uygulanmadı.

Lab, üretim arayüzünden ayrı ve deneysel bir modüldür. Amacı tahmin yürütmek değil, onaylı motorları gerçek Windows ortamında ölçmektir. Sahte veri veya başarılıymış gibi çalışan simülasyon kullanma.

## Lab ekranları

1. **Ortam:** Windows sürümü, CPU, RAM, GPU, boş disk, motor ve model sürümü, bağımlılık durumu.
2. **STT:** Mikrofon veya WAV dosyası, dil, model, nicemleme, thread sayısı, CPU/GPU seçimi, çıktı, süre.
3. **TTS:** Metin, dil, model, ses örneği, CPU/GPU, üretim durumu, WAV oynatma/kaydetme.
4. **Metin aktarımı:** Kullanıcının seçtiği hedef uygulamada aktarım ve pano davranışı.
5. **Rapor:** Ölçüm sonuçları, hatalar, ortam bilgileri; JSON ve CSV dışa aktarımı.

## STT deneyleri

- Türkçe kısa, orta ve uzun metinler.
- Türkçe yazılım terimleri, dosya adları, komutlar, noktalama; Türkçe ve İngilizce karışık konuşma.
- FR/EN örnekleri ve arka plan gürültüsü.
- Sessizlik, mikrofon kesintisi, boş kayıt ve yanlış model.
- Tiny, base ve small çok dilli modelleri; uygun nicemlenmiş sürümler. Medium/large ancak ortam yeterliyse.
- İlk yükleme ve sonraki sıcak çağrılar ayrı ölçülür.
- Yazılan referans metin mevcutsa WER/CER ve normalizasyon kuralı raporlanır. Referans yoksa doğruluk tahmin edilmez.
- Ses süresi, model yükleme süresi, transkripsiyon süresi, toplam süre, ilk sonuç gecikmesi, tepe RAM/CPU ve gerekiyorsa VRAM ölçülür.

## TTS deneyleri

- Türkçe cümleler, sayılar, tarih, kısaltma, İngilizce teknik kelimeler.
- Fransızca ve İngilizce aynı sabit profil ile denenir.
- Kısa/uzun paragraf ve farklı ses örneği kalitesi.
- Üretim süresi ile çıktı ses süresi, RTF (üretim süresi / ses süresi), model açılış süresi, RAM/CPU ve varsa VRAM.
- Kullanıcı dinleyerek anlaşılabilirlik, doğallık, ses benzerliği, aksan, telaffuz ve istenmeyen tekrarları ayrı değerlendirir.
- Aynı profil tekrar açılıp yeni bir metne uygulanabilmelidir.
- Windows CPU kurulumunda hata varsa gerçek hata kaydı ve bağımlılık sürümleri raporlanır; durum PASS sayılmaz.
- GPU deneyleri yalnızca desteklenen donanımda yürütülür.

## Ölçüm kuralları

Her deneyin kimliği, tarih/saat, donanım, işletim sistemi, motor/model revizyonu, parametreler, giriş uzunluğu, çıktı ve durum kaydedilir. Aynı girişle farklı motor ayarları karşılaştırılır. Uygun olduğunda tekrarlı çalıştırma yapılır; soğuk/sıcak ölçümleri karıştırılmaz. Ölçülmeyen veri “NOT RUN”, araç tarafından sağlanamayan veri “N/A” olur. Her sonuç gerçek çıktıyla ilişkilendirilir.

İlk Lab için hız ve RAM konusunda rastgele kabul eşikleri koyma. Proje sahibi kendi bilgisayarında elde edilen sonuçları gördükten sonra kabul sınırlarını belirler.
