# Son oturum (2026-12-27)

## Masaüstünü deneme adımları
İlk gerçek deneme 2026-12-26'da yapıldı ([sonuçlar](#ilk-masaüstü-denemesi-2026-12-26)); aşağıdaki liste kalanlar ve yeniden denemeler içindir. Sonuçlar [ECH-005](tasks/todo/ech-005-windows-masaustu.md) listesine yazılır.
1. `bin\echoink-desktop.exe` dosyasını açın. Kısayol başka uygulamadaysa uyarı çıkar; Ayarlar'dan değiştirin.
2. Ayarlar → "Motor ve modelleri denetle": iki motor ve seçili model "hazır" olmalı.
3. Yazdır sayfasında "Kaydı başlat" düğmesiyle kısa bir cümle söyleyip kaydı bitirin; metin önizlemeye gelmeli.
4. Ctrl+Alt+Space tuşlarını basılı tutarak konuşun, bırakın; hemen yeniden basın. İkinci kayıt siz bırakana kadar sürmeli.
5. Ayarlar'da otomatik yapıştırmayı açıp kaydedin, boş bir Not Defteri penceresinde kısayolla dikte edin. Metin yazılmalı, Enter gönderilmemeli, eski pano içeriği geri gelmeli. Uyarı: pano 700 ms sonra geri yüklenir; daha yavaş yapıştıran uygulamada dikte yerine eski pano içeriği çıkabilir. O zaman önizlemedeki metni "Metni kopyala" ile alın.
6. Dikte sürerken başka pencereye geçin: metin yazılmamalı, önizlemede kalmalı. Aynı pencerede sekme veya alan değiştirmeyin: bu her zaman fark edilmez, metin yanlış yere yazılabilir.
7. Kelimeler sayfasına bir İngilizce terim ve bir Türkçe harfli kelime yazıp kaydedin; ikincinin motora verilmeyeceği söylenmeli.
8. Seslendir sayfasında kısa bir metni seslendirip çalın.
9. Ses profilleri → "Örnek kaydet": kendi sesinizle 15–20 saniye konuşup bitirin. İzin beyanını işaretlemeden eklemeyi deneyin (reddedilmeli), sonra işaretleyip ekleyin ve bu sesle seslendirin.
10. Ayarlar'da mikrofonunuzu seçip kaydedin ve kısa bir dikte yapın. Mümkünse mikrofonu çıkarıp yeniden deneyin: hata görünmeli, başka mikrofona geçilmemeli.
11. Yazdır sayfasında "İngilizceye çevir" işaretini açın; ipucunda kısayolu da etkilediği yazmalı. Düğmeyle ve kısayolla Türkçe konuşun, sonra işareti kapatın.
12. Modeller sayfasında kurulu olmayan bir model varsa seçin. İndirme siz "İndir ve kur" düğmesine basmadan başlamamalı; iptal edip yeniden deneyin. Bu adım internet kullanır.
13. Lab sayfasını açın: kayıtlı ölçümler yeniden eskiye görünmeli.
14. Ses profilleri'nde izin beyanını işaretleyin, Ayarlar'dan arayüz dilini değiştirip kaydedin: beyan yeni dilde görünmeli, işaret kalkmalı.
15. Kayıt sürerken Win+L ile ekranı kilitleyip açın: kayıt durmuş olmalı, metin çıkmamalı, neden durduğu pencerede yazmalı. Aynısını örnek kaydında deneyin. Ana pencereyi küçültüp kısayolla kayıt yapın: ekranın altındaki gösterge görünmeli.
16. Kayıt sürerken bilgisayarı uykuya alıp uyandırın: kayıt durmuş olmalı, metin çıkmamalı, neden pencerede yazmalı. Aynısını örnek kaydında deneyin.
17. CLI bağlantısı, uygulama açıkken. Önce açık uygulamadan tepsiden çıkıp yeni derlenen exe'yi açın, CLI'yı da derleyin (`go build -o bin/echoink.exe ./cmd/echoink`). PowerShell'de, proje klasöründe:
    ```powershell
    bin\echoink.exe tts --text "Merhaba, bu bir bağlantı denemesidir." --lang tr --output "$env:TEMP\echoink-deneme.wav"
    bin\echoink.exe stt --file "$env:TEMP\echoink-deneme.wav" --lang tr
    ```
    İkisi de "Açık Echoink uygulaması kullanılıyor." yazmalı; metin yalnız terminalde görünmeli, pencere ve pano değişmemeli. `stt` sürerken pencereden dikte yapın: "Önceki yazıya çevirme işi bekleniyor…" görünmeli, iki iş de tamamlanmalı.
18. Tepsi simgesinden çıkın; Görev Yöneticisi'nde `whisper-cli` veya Echoink'in başlattığı `python` kalmamalı.
19. Uygulama kapalıyken 17. adımdaki iki komutu yeniden çalıştırın: "Echoink uygulaması açık değil; iş bu komutta çalışıyor." yazmalı ve iş yine tamamlanmalı.

## İlk masaüstü denemesi (2026-12-26)
Kullanıcı kendi bilgisayarında denedi. Çalışanlar:
- Motorlar hazır, bütün Whisper modelleri kurulu görünüyor.
- Pencere düğmesiyle ve Ctrl+Alt+Space ile gerçek mikrofondan Türkçe dikte. Bazı kelimeler hatalı; WER/CER ölçülmedi.
- Türkçe seslendirme; kullanıcı sesi çok iyi buldu. Bildirilen 11,4 saniye penceredeki "Ses hazır (11.4 sn)" iletisinden geliyor ve sesin uzunluğudur. Üretim süresi bu denemede ölçülmedi (NOT RUN).
- Not Defteri'ne otomatik yapıştırma.
- Ekran kilidinde ve uykuda kaydın durması ve bilgilendirme iletisi.

## Biten ve doğrulananlar
- ECH-001 bitti: `doctor` iki motoru ve dokuz STT modelini "ok" gösteriyor. Komutlar: [CLI](architecture/cli.md).
- ECH-002: gerçek whisper.cpp ve dokuz model çalışıyor ve ölçüldü ([Lab](lab.md#stt-ölçümü-2026-12-26)); `TestRealEngine` geçti (ECH-006 değişikliğinden sonra yeniden çalıştırılmadı).
- ECH-003: [Chatterbox worker'ı](../workers/chatterbox/README.md) yazıldı, 10 testi geçti. Gerçek motorla RTX 2060'ta TR/FR/EN ve uzun TR metin üretildi; CPU'da tek iş parçacığıyla TR/FR/EN üretildi (RTF 14–17). İptal ve kapanış iki cihazda denendi ([sonuçlar](lab.md#tts-ölçümü-2026-12-26)). Go'ya bağlandı (`internal/tts`, `lab tts`).
- ECH-006: kullanıcı komutları, ses profilleri, ayarlar, kelime listesi ve `internal/app` yazıldı. `go build`, `go vet ./...`, `go test -count=1 ./...` ve `TestRealCUDA` geçti; `echoink tts` (cuda) ve `echoink stt` (base) birer kez çalıştı. Geçici varsayılanlar [karar kaydında](project-decisions.md).
- ECH-005: [masaüstü uygulaması](architecture/desktop.md) yazıldı ve `internal/app` servisini kullanıyor. Testler taklit kayıt ve gizli pencereyle çalışır; ekrandaki ilk deneme yukarıdadır. CLI'dan gelen işleri alan sunucu bağlandı, gerçek boru ve taklit servisle test edildi.

## Yarım kalanlar ve devam noktası
- [ECH-005](tasks/todo/ech-005-windows-masaustu.md): deneme listesinin kalanı ve GUI kararı.
- [ECH-002](tasks/todo/ech-002-whisper-stt.md): Türkçe kayıtlarla WER/CER; ilk dikte denemesinde bazı kelimeler hatalıydı.
- [ECH-003](tasks/todo/ech-003-chatterbox-tts.md): izinli sesle profil (kayıt ve onay gelince), dinleme değerlendirmesi, CPU çökmesinin kök nedeni (worker günlüğünü okuma izni gerekiyor).
- [ECH-006](tasks/todo/ech-006-cli-ve-ses-profilleri.md): açık uygulamaya iletme (IPC) masaüstüne bağlandı; gerçek uygulama ve motorla deneme 17. ve 19. adımdadır. Yeni servis işlevleri masaüstü ekranına bağlandı; seed yalnız CLI'da. Türkçe harfli kelime ipuçları hâlâ atlanıyor.
- [ECH-007](tasks/todo/ech-007-kurulum-ve-lisans.md): kurulum, güncelleme, kit ve kaldırma geliştirme makinesinde denendi ([sonuçlar ve NOT RUN adımlar](../packaging/README.md)). Sıradaki: kitten kurulan kopyayla TTS/STT ve temiz, internetsiz makine. [Geçici seçim](project-decisions.md) onay bekliyor. `bin\echoink-setup.exe` 0.1.0 deneme izniyle derlendi ve [deneme için verilebilir](project-decisions.md#2026-12-27--setupexe-deneme-için-verilebilir); çevrimdışı kit verilmez. Bu dosyayla başka bir bilgisayarda kurulum NOT RUN.
- NOT RUN: izinli sesle profil ve klonlama, aşağıdaki dosyaların dinleme değerlendirmesi, Türkçe doğruluk (WER/CER), kelime listesinin etkisi, CLI ile gerçek mikrofon kaydı ve bu kayıtta gerçek kilit ve uyku, CLI ile hoparlörden çalma, konsolda Ctrl+C, Go üzerinden CPU üretimi, CPU'da sayı/tarih ve teknik metin, temiz ve ikinci makine, fiziksel çevrimdışı kullanım, `gofmt -l cmd internal`, `go test -race` (cgo kapalı).
- NOT RUN (masaüstü): gerçek uygulamayla CLI bağlantısı, Not Defteri dışındaki hedefler, eski pano içeriğinin geri gelmesi, tepsi menüsü, açılışta başlatma, ekran ölçekleme, arayüz dilini değiştirme, çıkışta motor süreçlerinin kapanması, uzak oturum ve kullanıcı değişiminde kaydın durması, pencere küçükken kayıt göstergesi.
- NOT RUN (yeni servis işlevleri): mikrofon değiştirme ve çıkarma, uygulamadan model indirme, `stt --clipboard` ile gerçek pano, gerçek motorla çeviri ve seed.
- `internal/voice` testleri önceki oturumda Windows'un virüs uyarısıyla engellenmişti; son değişiklikten sonra engelsiz çalıştı ve geçti. Uyarının nedeni bilinmiyor, yeniden çıkabilir.
- Taşınacak görev dosyaları (çalışanın taşıma yetkisi yoktu): `todo/ech-001-…` → `done/202612260112-ech-001-cekirdek-ve-lab-iskeleti.md`; `ech-002`, `ech-003`, `ech-005`, `ech-006` → `doing/`. Sonra [görev tablosundaki](tasks/README.md) bağlantılar düzeltilir.

## CPU çökmesinin kanıtı
- Ölçüm betiğinin hata metni: `RuntimeError: worker kapandı, çıkış kodu 3221225477` (`0xC0000005`, erişim ihlali).
- torch varsayılanı (6 iş parçacığı): 4 süreçte 7 üretim denemesi, 3 çökme; 3 süreç çöktü (sırasıyla 1., 2. ve 3. çağrıda), 1 süreç tek çağrıyla geçti.
- Tek iş parçacığı (worker'ın yeni varsayılanı): 3 süreçte 10 başarılı üretim, çökme yok.
- Kök neden bilinmiyor; hatalı modül N/A. Tek iş parçacığı kararlılık güvencesi değildir.

## Dinlenecek Türkçe dosyalar
`C:\Users\M3rc4nS\AppData\Local\Echoink\output\tts-deneme\` altında:
- `tr_kisa_cuda.wav`
- `tr_sayi_tarih_cuda.wav`
- `tr_teknik_cuda.wav`
- `tr_uzun_cuda.wav`
- `cpu-tek-is-parcacigi\tr_uzun_cpu.wav`

## Kullanıcının yapacakları
- 15–20 saniyelik kendi ses kaydı (tek kişi, gürültüsüz) ve kullanım onayı.
- Yukarıdaki dosyaları dinleyip telaffuz, sayı/tarih okunuşu, İngilizce terimler, atlanan kelime ve doğallığı değerlendirmek.
- CPU hızının kabul edilip edilmeyeceğine karar vermek.
- Gerçek Türkçe WAV kayıtları ve doğru metinleri (UTF-8).

## Commit durumu
Commit'leri ihsaHub atıyor. `go.mod` ve bazı eski Go dosyaları depoda olmayabilir; bunlar eksikse depo tek başına derlenmez. Proje sahibi `git status` ile bakıp eksikleri ekleyecek.
