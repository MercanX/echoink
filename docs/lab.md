# Echoink Lab

Durum: ortam, STT ve rapor bölümleri [CLI](architecture/cli.md) olarak yazıldı (GPU seçimi yok, yalnız CPU); dokuz model tek İngilizce örnekle ölçüldü ([sonuçlar](#stt-ölçümü-2026-12-26)), Türkçe ölçüm NOT RUN. TTS [worker ölçüm betiğiyle](#tts-ölçümü-2026-12-26) ve `echoink lab tts` ile ölçüldü; metin aktarımı ve ekranlar planlı.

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

## STT ölçümü (2026-12-26)

Koşullar:
- Ses: whisper.cpp'nin resmî `jfk.wav` örneği, İngilizce, 11 sn. Tek örnektir; Türkçe doğruluk veya model önerisi çıkarılamaz.
- Ortam: Windows 10 22H2 (19045), Ryzen 5 3500 (6 çekirdek), 16 GB RAM; whisper.cpp v1.9.6 (derleme b5907), yalnız CPU, 4 iş parçacığı.
- Tekrar: model başına tek süreçte 1 soğuk + 4 sıcak çağrı (`lab stt --lang en --runs 5 --threads 4`), tek koşu.
- "Soğuk" yeni süreç ve model yüklemesidir; disk önbelleği temizlenmedi. Soğuk süre yüklemeyi içerir. Tepe RAM ve CPU süresi beş çağrının tamamına aittir.
- RTF = süre / ses süresi; tabloda sıcak çağrılar için verildi.

| Model | Soğuk ms | Sıcak ms (en az–en çok) | Sıcak RTF | Model yükleme ms | Toplam ms | Tepe RAM MB | CPU ms |
|---|---:|---:|---:|---:|---:|---:|---:|
| tiny | 703,2 | 534,9–553,6 | 0,049–0,050 | 91,7 | 2895,3 | 192,6 | 11171,9 |
| tiny-q5_1 | 801,6 | 675,1–768,3 | 0,061–0,070 | 57,6 | 3666,7 | 149,6 | 13906,2 |
| tiny-q8_0 | 686,2 | 541,2–548,0 | 0,049–0,050 | 73,2 | 2887,8 | 160,9 | 11281,2 |
| base | 1234,9 | 994,6–1012,7 | 0,090–0,092 | 153,6 | 5285,9 | 300,4 | 20203,1 |
| base-q5_1 | 1454,8 | 1296,9–1316,8 | 0,118–0,120 | 80,7 | 6698,4 | 216,8 | 26046,9 |
| base-q8_0 | 1268,2 | 1111,8–1153,9 | 0,101–0,105 | 96,4 | 5809,5 | 237,5 | 21562,5 |
| small | 4126,6 | 3246,6–3607,5 | 0,295–0,328 | 424,4 | 18080,0 | 767,6 | 66218,8 |
| small-q5_1 | 6024,5 | 4440,9–4902,1 | 0,404–0,446 | 186,1 | 24552,0 | 484,4 | 87281,2 |
| small-q8_0 | 3732,0 | 3325,9–3500,5 | 0,302–0,318 | 235,9 | 17401,3 | 555,6 | 66656,2 |

- WER/CER: NOT RUN (referans metin verilmedi). VRAM: N/A.
- Bulgu: konuşma içermeyen hafif gürültüde (5 sn, genlik 0,005) motor "[Bell]" metnini üretti. Sessizlik denetimi yalnız 0,001 eşiğinin altını reddeder; eşik gerçek mikrofon kayıtlarıyla değerlendirilecek.

## TTS ölçümü (2026-12-26)

Koşullar:
- Ortam: Windows 10 22H2 (19045), Ryzen 5 3500 (6 çekirdek), 16 GB RAM, RTX 2060 6 GB (sürücü 560.94). Python 3.11.9, torch 2.6.0+cu124. Sürümler [karar kaydında](project-decisions.md).
- Araç: `workers/chatterbox/measure.py`, metinler `cases.json`, `seed` 42. Komutlar [worker README](../workers/chatterbox/README.md) içinde.
- "İlk" süreçteki ilk üretimdir, model yüklemesi ayrıdır; disk önbelleği temizlenmedi. Diğer uygulamalar açıktı ve boş RAM koşudan koşuya değişti. Her satır tek koşudur.
- RTF = üretim süresi / ses süresi. Motor parça parça ses vermez; ilk ses gecikmesi bütün üretimi kapsar.
- Tepe RAM süreç çalışma kümesi, VRAM `torch.cuda.max_memory_reserved`.

### GPU (RTX 2060)

| Metin | Ses sn | Üretim sn | RTF |
|---|---:|---:|---:|
| TR sayı ve tarih (ilk) | 10,08 | 23,31 | 2,31 |
| TR teknik | 7,60 | 9,24 | 1,22 |
| TR uzun (606 karakter, 3 parça) | 32,94 | 33,98 | 1,03 |
| TR kısa | 4,08 | 5,09 | 1,25 |
| FR kısa | 4,64 | 5,28 | 1,14 |
| EN kısa | 5,72 | 6,29 | 1,10 |

- Başka koşu, TR kısa: ilk 12,08 sn (RTF 2,96); 3 sıcak tekrar 3,93–4,81 sn (RTF 0,96–1,18).
- Model yükleme (import + özet denetimi + yükleme): 36–87 sn, 3 ölçüm.
- Tepe RAM 4451–4958 MB; ayrılan VRAM 3364–3964 MB.
- İptal: 0,002 sn içinde `canceled`, çıktı ve geçici dosya kalmadı; sonraki üretim çalıştı.

### GPU, Go üzerinden (`lab tts`)

TR, 63 karakter, `--runs 2`, tek koşu; aynı anda Go testleri de çalışıyordu.
- Model yükleme 91,8 sn; ilk çağrı yüklemeyle 99,7 sn (3,76 sn ses); ikinci çağrı 4,54 sn (4,20 sn ses, RTF 1,08). Tepe VRAM 3221,7 MB.
- Ayrı koşuda (`TestRealCUDA`): yükleme 76,4 sn; üretim ortasında iptal worker'ı kapatmadı, aynı süreç sonraki sesi üretti, kapanışta süreç bitti.

### Yükleme hazırlığı, aşama aşama (2026-12-27)

Model ağırlığı yüklenmeden ölçüldü: torch ve chatterbox içe aktarımı ile gerçek model dosyalarının (3,2 GB) SHA-256 doğrulaması. Her satır yeni süreç; disk önbelleği temizlenmedi. Echoink açıktı ve modeli ekran kartında yüklüydü (5845/6144 MiB); boş RAM 0,8–3,6 GB arasında değişti. torch 2.6.0+cu124, Ryzen 5 3500, 16 GB RAM.

Art arda üç koşu, mevcut kod (sn):

| Koşu | torch | Doğrulama | chatterbox | Toplam |
|---|---:|---:|---:|---:|
| 1 (ilk) | 7,83 | 9,95 | 35,12 | 52,90 |
| 2 | 2,77 | 9,77 | 9,75 | 22,29 |
| 3 | 2,66 | 9,76 | 9,63 | 22,06 |

İki iyileştirme denemesi, mevcut sırayla dönüşümlü 5 tur; ortanca (en az–en çok), sn:

| Yöntem | İçe aktarma | Doğrulama | Toplam |
|---|---:|---:|---:|
| Mevcut (sırayla) | 11,26 (10,90–11,40) | 9,66 (9,46–17,36) | 20,81 (20,45–28,65) |
| Dosyalar paralel | 12,38 (11,39–14,67) | 9,06 (8,45–9,14) | 21,46 (19,88–23,80) |
| Paralel + içe aktarmayla aynı anda | 21,87 (19,72–29,93) | 9,38 (9,16–11,47) | 21,87 (19,72–29,93) |

- İyileşme görülmediği için kod değiştirilmedi. Eşzamanlı yöntemde içe aktarma yavaşladı; iki işin aynı diski beklemesi tahmindir.
- Özet hesabı tek başına darboğaz değil: bellekteki 1 GiB 0,57 sn sürdü. Süre dosya okumasında.
- Derlenmiş Python dosyaları (`.pyc`) yokken içe aktarma 50,92 sn (1 koşu), varken 9,37–9,60 sn (2 koşu). Bu makinede dosyalar mevcut. Worker `-B` ile açıldığı için eksik olanı kendisi yazmaz; onları kurulumun içe aktarma denetimi üretir.
- Ağırlıkların yüklenmesi (`from_local`), CUDA yüklemesi ve ses üretimi bu koşuda NOT RUN; sonraki ölçüm aşağıda.

### Tam yükleme, CUDA (2026-12-27)

Echoink kapalı, her satır yeni süreç, disk önbelleği temizlenmedi. RTX 2060, torch 2.6.0+cu124, Ryzen 5 3500, 16 GB RAM.

Önceki kod, `measure.py` (sn, MB). "Yükleme" chatterbox içe aktarımını ve `from_local`'ı kapsar.

| Koşu | torch | Doğrulama | Yükleme | Toplam | Tepe RAM | Ayrılan VRAM |
|---|---:|---:|---:|---:|---:|---:|
| 1 (ilk) | 2,19 | 12,16 | 31,42 | 45,78 | 4819 | 3324 |
| 2 | 2,65 | 3,81 | 23,55 | 30,01 | 4793 | 3324 |
| 3 | 3,09 | 4,22 | 28,86 | 36,16 | 4822 | 3324 |

`from_local` kırılımı (tek koşu, 15,2 sn; çalışırken sarmalanarak): T3 kurma 5,53, `s3gen.pt` okuma 4,00, S3Gen kurma 2,71, T3 ve S3 ağırlıklarını aktarma ve ekran kartına taşıma toplam yaklaşık 2,1. Ayrı bir cProfile koşusunda (profil yüküyle) yaklaşık 7,35 sn, dosyadan hemen sonra üzerine yazılan rastgele başlangıç ağırlıklarına gitti.

Değişiklik: `from_local` sırasında `torch.nn.init` rastgele doldurmaları atlanıyor. Yalnız `engine.load`, önce/sonra dönüşümlü 3'er koşu; ortanca (en az–en çok), sn:

| Kod | Yükleme | Toplam |
|---|---:|---:|
| Önce | 21,39 (19,20–24,50) | 27,12 (24,83–30,48) |
| Sonra | 12,97 (11,98–13,11) | 18,61 (17,45–18,99) |

- Sabit revizyonda 2883 tensör (parametre, buffer, tensör öznitelik) iki yöntemde aynı. Model veya torch sürümü değişirse bu karşılaştırma yinelenmeli.
- Değişiklikten sonra worker ile 3 koşu: toplam 17,28 / 22,59 / 23,88 sn; Türkçe cümle üretildi (4,08 sn ses). Tepe RAM 4844–4905 MB, öncekinden (4793–4822) biraz yüksek; dönüşümlü ölçülmedi.
- Kapanışta worker süreci kalmadı, VRAM boşaldı.
- CPU yüklemesi ve dinleme değerlendirmesi: NOT RUN.

### CPU, tek iş parçacığı (worker varsayılanı)

| Metin | Ses sn | Üretim sn | RTF | Tekrar |
|---|---:|---:|---:|---:|
| TR kısa, ilk | 4,84 | 75,3–78,7 | 15,6–16,3 | 2 |
| TR kısa, sıcak | 4,84 | 67,7–74,7 | 14,0–15,4 | 4 |
| FR kısa | 5,04 | 74,4 | 14,8 | 1 |
| EN kısa | 5,32 | 76,7 | 14,4 | 1 |
| TR uzun (3 parça) | 36,98 | 634,2 | 17,2 | 1 |

- Model yükleme 38–138 sn (3 ölçüm). Tepe RAM 5126–6165 MB; ayrılan bellek (commit) yaklaşık 8950 MB.
- İptal 0,05 sn; sonraki üretim 75,9 sn ile çalıştı; kapanış 0 koduyla.
- Sayı/tarih ve teknik metin CPU'da NOT RUN.

### CPU, torch varsayılanı (6 iş parçacığı): PASS değil

| Süreç | Başarılı çağrı (üretim sn) | Sonuç |
|---|---|---|
| 1 | 76,0 | tek çağrı istendi, geçti |
| 2 | 58,4 | 2. çağrıda çöktü |
| 3 | 64,0 ve 47,1 | 3. çağrıda çöktü |
| 4 | – | 1. çağrıda çöktü |

Çökme kodu `0xC0000005`. Windows uygulama olay günlüğünde kayıt bulunamadı; hatalı modül N/A. Tek iş parçacığında 3 süreçte 10 başarılı üretim isteğinde çökme görülmedi. Bu, kök neden kanıtı veya kararlılık güvencesi değildir.

### NOT RUN
İzinli ses örneğiyle klonlama ve benzerlik; dinleme (anlaşılırlık, telaffuz, kelime kaybı); ağ fiziksel olarak kesikken deneme (yalnız süreç içi ağ engeli ve çevrimdışı modla denendi); CUDA yokken `load`; ikinci makinede kurulum.
