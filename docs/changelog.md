# Değişiklik kaydı

## Yayınlanmadı
- 2026-12-26: Belge düzeni, ECH-001 – ECH-008 görev dosyaları, boş klasör iskeleti ve `.gitignore` oluşturuldu; git deposu GitHub adresine bağlandı. Uygulama kodu yok.
- 2026-12-26: `Echoink-PROJECT.md` içeriği `docs/` altındaki konu belgelerine taşındı ve dosya kaldırıldı.
- 2026-12-26: Go çekirdek, `echoink doctor`, `lab stt` ve `lab export` komutları eklendi (ECH-001). whisper.cpp adapter'ı, WAV ve mikrofon girdisi, WER/CER yazıldı (ECH-002 sürüyor).
- 2026-12-26: whisper.cpp v1.9.6 (derleme b5907) ve dokuz model SHA-256 ile sabitlendi, gerçek motorla denendi ve ölçüldü. Motor klasöründe listede olmayan DLL reddediliyor; tekrarlar farklı metin üretirse bildiriliyor.
- 2026-12-26: Chatterbox worker'ı (`workers/chatterbox`) ve ölçüm betiği eklendi; motor, model ve paketler sabitlendi (ECH-003 sürüyor). RTX 2060'ta TR/FR/EN ses üretildi; CPU'da aralıklı çökme açık.
- 2026-12-26: Chatterbox Go'ya bağlandı; `stt`, `tts`, `voice`, `engines`, `models`, `settings` ve `lab tts` komutları, izin beyanlı ses profilleri, kelime listesi ve ortak servis (`internal/app`) eklendi (ECH-006 sürüyor). `doctor` TTS durumunu gösteriyor. `[Bell]` gibi ses etiketleri metne alınmıyor. Çıkış kodu 8 artık hoparlör hatasını da kapsıyor.
- 2026-12-26: Windows masaüstü uygulaması eklendi (`cmd/echoink-desktop`, ECH-005 sürüyor): tepsi, genel kısayol, dikte, önizleme ve isteğe bağlı yapıştırma, seslendirme, ses profilleri, TR/EN arayüz. Gerçek kısayol, mikrofon ve metin aktarımı denenmedi.
- 2026-12-26: Masaüstüne kelime listesi sayfası, uygulama içinde profil örneği kaydı ve ayarları varsayılana döndürme eklendi. Dikte biter bitmez kısayola yeniden basılınca yeni kaydın erken bitmesi düzeltildi. Ayar kaydı, CLI'nın aynı sırada yaptığı değişikliği artık ezmiyor; profil silme ve ad değiştirme uyarıları gösteriliyor.
- 2026-12-26: Servise ve CLI'ya mikrofon seçimi, `models install`, STT iş parçacığı ayarı, `stt --translate`, `stt --clipboard`, `tts --seed` ve TR/EN izin beyanı eklendi; hata ve uyarılar kararlı kod taşıyor. Servise Lab özeti eklendi. Masaüstü ekranına bağlanmadı; gerçek mikrofon, indirme, pano ve motorla denenmedi.
- 2026-12-26: Masaüstüne Modeller (kurma, ilerleme, iptal, yeniden deneme) ve Lab özeti sayfaları, mikrofon ve iş parçacığı seçimi, İngilizceye çeviri işareti eklendi. Hatalar, uyarılar ve izin beyanı arayüz dilinde gösteriliyor; dil değişince izin işareti kalkıyor. Gerçek mikrofon, indirme ve motorla denenmedi.
- 2026-12-26: Masaüstünde ekran kilidi, uyku ve oturum değişimi süren kaydı durduruyor; ses yazıya çevrilmiyor. Yarıda kesilen yazım "kısmen yazıldı" diye bildiriliyor, çıkış takılan işi en çok 4 saniye bekliyor, yeni örnek kaydı başarılı olmadan eskisi silinmiyor, kayıt göstergesi ana pencereden bağımsız. Eksik ve bozuk model ayrılıyor; bozuk Lab kaydı sağlamları gizlemiyor. Taklitle test edildi; gerçek kilit, uyku ve mikrofonla denenmedi.
- 2026-12-26: Çökmeden kalan geçici ses dosyaları sonraki açılışta siliniyor.
- 2026-12-26: ECH-007: kurulum betiklerinde güncelleme, geri alma, kit doğrulama, kaldırma ve yol hataları düzeltildi; lisans dosyaları pakete ve kite eklendi (NOT RUN).
