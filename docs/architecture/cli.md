# CLI sözleşmesi (önerilen)

Aşağıdaki arayüz henüz uygulanmış komutlar değildir. İlk geliştirme hedefidir.

```powershell
echoink --help
echoink doctor
echoink engines list
echoink models list
echoink stt --file "recording.wav" --lang tr
echoink stt --record --lang tr --clipboard
echoink tts --text "Merhaba dünya." --lang tr --voice benim-sesim --output "hello.wav"
echoink tts --input "metin.txt" --voice benim-sesim --output "metin.wav"
echoink voice list
echoink voice add --name benim-sesim --sample "reference.wav"
echoink voice remove --name benim-sesim
echoink lab
```

- UTF-8 metin; dosya yolu ve boşluklu argüman desteği.
- TTS uzun girdilerde dosya ve stdin desteği.
- Makine tarafından tüketilen JSON sonuç seçeneği; insan tarafından okunan sade hata mesajları.
- Normal metin/JSON çıktısı stdout; tanılama stderr.
- Başarıda 0, hatada sıfır dışı çıkış kodu; iptal ve zaman aşımı ayrıştırılır.
- CLI yardımında gerçek desteklenen seçenekler listelenir.
- Hiçbir başarısız işlem başarı gibi gösterilmez.
