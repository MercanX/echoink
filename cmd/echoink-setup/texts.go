package main

var procUserLanguage = kernel32.NewProc("GetUserDefaultUILanguage")

// language Windows Türkçeyse "tr", değilse "en" verir.
func language() string {
	if id, _, _ := procUserLanguage.Call(); id&0x3ff == 0x1f { // LANG_TURKISH
		return "tr"
	}
	return "en"
}

var texts = map[string]map[string]string{
	"tr": {
		"title":            "Echoink kurulumu",
		"intro":            "Echoink'te kullanmak istediğiniz bölümleri seçin. Yalnız sizin Windows hesabınıza kurulur; yönetici izni gerekmez. Kurulum için internet gerekir.",
		"dictation":        "&Yazıya çevirme",
		"dictation.detail": "Konuşmanızı yazıya çevirir.",
		"speech":           "&Seslendirme",
		"speech.detail":    "Yazıyı sese çevirir. Yaklaşık 9 GB indirir ve diskte yer kaplar. NVIDIA ekran kartı önerilir. Sonradan da ekleyebilirsiniz. Hazır sesin kime ait olduğu bilinmiyor.\nKötüye kullanmayın: başkasının sesini izinsiz klonlamayın, kimseyi aldatmayın.",
		"install":          "&Kur",
		"cancel":           "İptal",
		"close":            "Kapat",
		"open":             "Echoink'i &aç",
		"licenses":         "&Lisans metinleri",
		"log":              "Ayrıntı &günlüğünü aç",
		"ready":            "Başlamak için Kur'a basın.",
		"choose":           "En az bir bölüm seçin.",
		"prepare":          "Dosyalar hazırlanıyor…",
		"phase.dictation":  "Yazıya çevirme kuruluyor…",
		"phase.speech":     "Seslendirme kuruluyor… Bu adım uzun sürebilir; yüzde her zaman gösterilemez.",
		"download":         "%s\nİndiriliyor: %s (%%%d)",
		"canceling":        "Kurulum durduruluyor…",
		"confirm":          "Kurulum sürüyor. Durdurulsun mu?",
		"done":             "Kurulum tamamlandı. Echoink'i şimdi açabilirsiniz; Başlat menüsünde de bulunur.",
		"twice":            "Echoink kurulumu zaten açık.",
		"open.failed":      "Açılamadı. Başlat menüsünden Echoink'i açmayı deneyin.",
		"file.failed":      "Dosya açılamadı.",
		"fail.canceled":    "Kurulum durduruldu. İstediğiniz zaman Kur'a basıp yeniden başlatabilirsiniz.",
		"fail.network":     "İndirme tamamlanamadı. İnternet bağlantınızı denetleyip Kur'a yeniden basın.",
		"fail.disk":        "Diskte yeterli yer yok. Yer açıp Kur'a yeniden basın.",
		"fail.running":     "Echoink şu anda açık. Kapatın (saatin yanındaki simgesinden de çıkın), sonra Kur'a yeniden basın.",
		"fail.damaged":     "İnen dosya beklenenle aynı değil, bu yüzden kullanılmadı. Kur'a yeniden basın.",
		"fail.runtime":     "Bilgisayarınızda Microsoft Visual C++ Redistributable (x64) eksik görünüyor. Microsoft'un sitesinden kurun: https://aka.ms/vs/17/release/vc_redist.x64.exe Sonra Kur'a yeniden basın.",
		"fail.folder":      "Kurulum klasöründe Echoink kurulumunun koymadığı dosyalar var; bunlara dokunulmadı. Klasörün adı ayrıntı günlüğünde yazıyor.",
		"fail.package":     "Kurulum dosyası eksik veya bozuk. Dosyayı yeniden alıp deneyin.",
		"fail.unknown":     "Kurulum tamamlanamadı. Kur'a yeniden basın; sorun sürerse ayrıntı günlüğünü size dosyayı veren kişiye gösterin.",
	},
	"en": {
		"title":            "Echoink Setup",
		"intro":            "Choose the parts of Echoink you want to use. It is installed only for your Windows account; administrator permission is not needed. Setup needs an internet connection.",
		"dictation":        "&Dictation",
		"dictation.detail": "Turns your speech into text.",
		"speech":           "&Text to speech",
		"speech.detail":    "Turns text into speech. Downloads about 9 GB and uses that much disk space. An NVIDIA graphics card is recommended. You can also add it later. It is not known whose voice the built-in voice is.\nDo not misuse it: do not clone anyone's voice without permission or deceive people.",
		"install":          "&Install",
		"cancel":           "Cancel",
		"close":            "Close",
		"open":             "&Open Echoink",
		"licenses":         "&License texts",
		"log":              "Open detail lo&g",
		"ready":            "Press Install to begin.",
		"choose":           "Choose at least one part.",
		"prepare":          "Preparing files…",
		"phase.dictation":  "Installing dictation…",
		"phase.speech":     "Installing text to speech… This step can take a long time; a percentage cannot always be shown.",
		"download":         "%s\nDownloading: %s (%d%%)",
		"canceling":        "Stopping setup…",
		"confirm":          "Setup is still running. Stop it?",
		"done":             "Setup is complete. You can open Echoink now; it is also in the Start menu.",
		"twice":            "Echoink Setup is already open.",
		"open.failed":      "Could not open it. Try opening Echoink from the Start menu.",
		"file.failed":      "The file could not be opened.",
		"fail.canceled":    "Setup was stopped. You can press Install to start it again at any time.",
		"fail.network":     "The download could not be completed. Check your internet connection and press Install again.",
		"fail.disk":        "There is not enough disk space. Free some space and press Install again.",
		"fail.running":     "Echoink is open. Close it (also exit from its icon next to the clock), then press Install again.",
		"fail.damaged":     "A downloaded file is not what was expected, so it was not used. Press Install again.",
		"fail.runtime":     "Microsoft Visual C++ Redistributable (x64) seems to be missing on your computer. Install it from Microsoft: https://aka.ms/vs/17/release/vc_redist.x64.exe Then press Install again.",
		"fail.folder":      "The install folder contains files that Echoink Setup did not put there; they were not touched. The detail log shows the folder.",
		"fail.package":     "The setup file is incomplete or damaged. Get the file again and retry.",
		"fail.unknown":     "Setup could not be completed. Press Install again; if it keeps failing, show the detail log to the person who gave you this file.",
	},
}
