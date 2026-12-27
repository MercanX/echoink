package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/ipc"
	"echoink/internal/stt"
	"echoink/internal/voice"
	"echoink/internal/winint"
	"echoink/locales"
)

const (
	className    = "EchoinkDesktopWindow"
	holdTimer    = 1
	holdPeriod   = 30 // ms
	closeTimeout = 4 * time.Second
	suspendWait  = time.Second // Windows uyku iletisine yaklaşık iki saniye tanır
)

var (
	speechLangs = []string{"tr", "fr", "en", "de", "auto"}
	voiceLangs  = speechLangs[:4] // "auto" dışındakiler
	devices     = []string{"cuda", "cpu"}
	modes       = []string{modeHold, modeToggle}
)

type control struct {
	id, page int
	class    string
	key      string // dil dosyasındaki metin
	style    uint32
}

const (
	button   = wsTabStop
	checkbox = wsTabStop | 0x3 | 0x2000             // AUTOCHECKBOX | MULTILINE
	combo    = wsTabStop | 0x3 | wsVScroll          // DROPDOWNLIST
	edit     = wsTabStop | 0x80                     // AUTOHSCROLL
	memo     = wsTabStop | 0x4 | 0x40 | 0x1000 | wsVScroll // MULTILINE | AUTOVSCROLL | WANTRETURN
	readOnly = 0x4 | 0x40 | 0x800 | wsVScroll
	list     = wsTabStop | 0x1 | 0x100 | wsVScroll // NOTIFY | NOINTEGRALHEIGHT
	noPrefix = 0x80
	report   = wsTabStop | 0x1 | 0x8 | 0x8000 // LVS_REPORT | SHOWSELALWAYS | NOSORTHEADER
	picture  = 0xE                            // SS_BITMAP
)

// Sıra Tab tuşunun sırasıdır; etiketler ekran okuyucu için denetimden önce gelir.
var controls = []control{
	{idTabs, pageAll, "SysTabControl32", "", wsTabStop},

	{idRecord, pageDictate, "BUTTON", "dictate.start", button},
	{idRecordCancel, pageDictate, "BUTTON", "dictate.cancel", button},
	{idTranslate, pageDictate, "BUTTON", "dictate.translate", checkbox},
	{idHint, pageDictate, "STATIC", "", noPrefix},
	{idPreviewLabel, pageDictate, "STATIC", "dictate.preview", 0},
	{idPreview, pageDictate, "EDIT", "", memo},
	{idCopy, pageDictate, "BUTTON", "dictate.copy", button},
	{idSaveText, pageDictate, "BUTTON", "dictate.save", button},

	{idTextLabel, pageSpeak, "STATIC", "speak.text", 0},
	{idText, pageSpeak, "EDIT", "", memo},
	{idSpeakLangLabel, pageSpeak, "STATIC", "speak.language", 0},
	{idSpeakLang, pageSpeak, "COMBOBOX", "", combo},
	{idSpeakVoiceLabel, pageSpeak, "STATIC", "speak.voice", 0},
	{idSpeakVoice, pageSpeak, "COMBOBOX", "", combo},
	{idSpeak, pageSpeak, "BUTTON", "speak.start", button},
	{idSpeakCancel, pageSpeak, "BUTTON", "speak.cancel", button},
	{idPlay, pageSpeak, "BUTTON", "speak.play", button},
	{idSaveAudio, pageSpeak, "BUTTON", "speak.save", button},

	{idSoundKeepLabel, pageSounds, "STATIC", "sounds.keep", 0},
	{idSoundKeep, pageSounds, "COMBOBOX", "", combo},
	{idSoundKeepSave, pageSounds, "BUTTON", "sounds.keep_save", button},
	{idSoundInfo, pageSounds, "STATIC", "", noPrefix},
	{idSoundList, pageSounds, "SysListView32", "", report},
	{idSoundPlay, pageSounds, "BUTTON", "sounds.play", button},
	{idSoundStop, pageSounds, "BUTTON", "sounds.stop", button},
	{idSoundSave, pageSounds, "BUTTON", "sounds.save", button},
	{idSoundDelete, pageSounds, "BUTTON", "sounds.delete", button},
	{idSoundDeleteAll, pageSounds, "BUTTON", "sounds.delete_all", button},

	{idVoiceListLabel, pageVoices, "STATIC", "voices.list", 0},
	{idVoiceList, pageVoices, "LISTBOX", "", list},
	{idVoicePlay, pageVoices, "BUTTON", "voices.play", button},
	{idVoiceRename, pageVoices, "BUTTON", "voices.rename", button},
	{idVoiceRemove, pageVoices, "BUTTON", "voices.remove", button},
	{idVoiceNameLabel, pageVoices, "STATIC", "voices.name", 0},
	{idVoiceName, pageVoices, "EDIT", "", edit},
	{idVoiceLangLabel, pageVoices, "STATIC", "speak.language", 0},
	{idVoiceLang, pageVoices, "COMBOBOX", "", combo},
	{idVoiceFile, pageVoices, "BUTTON", "voices.file", button},
	{idVoiceRecord, pageVoices, "BUTTON", "voices.record", button},
	{idVoiceFileName, pageVoices, "STATIC", "", noPrefix | 0x4000}, // yol ortadan kısaltılır
	{idConsent, pageVoices, "BUTTON", "", checkbox},
	{idVoiceAdd, pageVoices, "BUTTON", "voices.add", button},

	{idWordsHint, pageWords, "STATIC", "words.hint", noPrefix},
	{idWordsLabel, pageWords, "STATIC", "words.label", 0},
	{idWords, pageWords, "EDIT", "", memo},
	{idWordsPath, pageWords, "STATIC", "", noPrefix | 0x4000},
	{idWordsSave, pageWords, "BUTTON", "words.save", button},
	{idWordsReload, pageWords, "BUTTON", "words.reload", button},

	{idModelListLabel, pageModels, "STATIC", "models.list", 0},
	{idModelList, pageModels, "LISTBOX", "", list},
	{idModelInfo, pageModels, "STATIC", "", noPrefix},
	{idInstallState, pageModels, "STATIC", "", noPrefix},
	{idInstall, pageModels, "BUTTON", "", button},
	{idInstallCancel, pageModels, "BUTTON", "models.cancel", button},
	{idInstallNote, pageModels, "STATIC", "models.internet", noPrefix},

	{idLangLabel, pageSettings, "STATIC", "settings.language", 0},
	{idLang, pageSettings, "COMBOBOX", "", combo},
	{idModelLabel, pageSettings, "STATIC", "settings.model", 0},
	{idModel, pageSettings, "COMBOBOX", "", combo},
	{idMicLabel, pageSettings, "STATIC", "settings.microphone", 0},
	{idMic, pageSettings, "COMBOBOX", "", combo},
	{idThreadsLabel, pageSettings, "STATIC", "settings.threads", 0},
	{idThreads, pageSettings, "COMBOBOX", "", combo},
	{idDeviceLabel, pageSettings, "STATIC", "settings.device", 0},
	{idDevice, pageSettings, "COMBOBOX", "", combo},
	{idHotkeyLabel, pageSettings, "STATIC", "settings.hotkey", 0},
	{idHotkey, pageSettings, "EDIT", "", edit},
	{idModeLabel, pageSettings, "STATIC", "settings.mode", 0},
	{idMode, pageSettings, "COMBOBOX", "", combo},
	{idUILabel, pageSettings, "STATIC", "settings.ui", 0},
	{idUI, pageSettings, "COMBOBOX", "", combo},
	{idAutoPaste, pageSettings, "BUTTON", "settings.autopaste", checkbox},
	{idAutoPasteHint, pageSettings, "STATIC", "settings.autopaste_hint", 0},
	{idAutostart, pageSettings, "BUTTON", "settings.autostart", checkbox},
	{idSaveSettings, pageSettings, "BUTTON", "settings.save", button},
	{idCheck, pageSettings, "BUTTON", "settings.check", button},
	{idResetSettings, pageSettings, "BUTTON", "settings.reset", button},
	{idLogo, pageSettings, "STATIC", "", picture}, // süs: program adı pencere başlığındadır

	{idLabHint, pageLab, "STATIC", "lab.hint", noPrefix},
	{idLab, pageLab, "EDIT", "", readOnly | wsTabStop},
	{idLabReload, pageLab, "BUTTON", "lab.reload", button},

	{idStatus, pageAll, "EDIT", "", readOnly},
}

// ui penceredir. Alanlarına yalnız arayüz iş parçacığı erişir; diğer
// goroutine'ler post kullanır.
type ui struct {
	app       *app.App
	texts     map[string]string
	prefs     prefs
	settings  app.Settings
	voices    []app.Voice
	models    []string
	spoken    string // son üretilen ses
	voiceFile string // eklenecek örnek; uygulamada kaydedildiyse sampleFile()
	sampleLen time.Duration
	// stopSample profil örneği kaydedilirken doludur ve kaydı bitirir.
	stopSample func()
	pages
	soundPage

	hwnd, overlay, font uintptr
	icons               [2]uintptr // pencerenin küçük ve büyük simgesi
	logo                uintptr
	ctl                map[int]uintptr
	dpi, page           int
	tray                winint.Tray
	trayOK, trayHinted  bool
	hotkey              winint.Hotkey
	hotkeyOK, holding   bool
	quitting            bool
	closeWait           time.Duration
	// registerSession yalnız gerçek pencerede doludur; testler oturumu izlemez.
	registerSession          func(hwnd uintptr) error
	sessionOK, sessionWarned bool
	msgShow, msgTaskbar uint32
	// showTop ana pencerenin ve göstergenin görünürlüğünü değiştirir, toFront
	// pencereyi öne alıp odağı verir. Testler ekrana çıkmadan isteği kaydeder.
	showTop func(hwnd, cmd uintptr)
	toFront func()

	dict  dictation
	tasks tasks
	srv   *ipc.Server // CLI bağlantısı; açılamadıysa nil

	postMu sync.Mutex
	posted []func()
}

// active pencere yordamının kullandığı tek penceredir.
var active *ui

var wndProc = syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
	if active != nil {
		if r, done := active.handle(hwnd, uint32(msg), wp, lp); done {
			return r
		}
	}
	r, _, _ := procDefWindowProc.Call(hwnd, msg, wp, lp)
	return r
})

// Run pencereyi açar ve uygulama kapanana kadar döner. trayOnly pencereyi gizli başlatır.
func Run(trayOnly bool) error {
	runtime.LockOSThread() // kısayol ve pencere iletileri bu iş parçacığına gelir
	defer runtime.UnlockOSThread()

	show := registerMessage("EchoinkShowWindow")
	_, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(wide(`Local\EchoinkDesktop`))))
	if errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		if h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(wide(className))), 0); h != 0 {
			procSetForegroundWindow.Call(h)
			procPostMessage.Call(h, uintptr(show), 0, 0)
		}
		return nil
	}
	procSetDpiContext.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	procCoInitializeEx.Call(0, 2)       // dosya pencereleri için
	a, err := app.Open()
	if err != nil {
		return err
	}
	u, err := newUI(a)
	if err != nil {
		return errors.Join(err, a.Close())
	}
	u.msgShow, u.msgTaskbar = show, registerMessage("TaskbarCreated")
	u.tray = winint.Tray{Window: u.hwnd, Message: wmTray, Icons: trayIcons()}
	u.trayOK = u.tray.Add(winint.IconIdle, u.t("app.name")) == nil
	u.bindHotkey()
	u.load()
	if !trayOnly || !u.trayOK {
		u.open()
	}
	u.registerSession = registerSession
	u.watchSession()
	u.startServer(a)
	u.startSounds(!trayOnly || !u.trayOK)
	u.loop()
	if !u.quitting { // ileti döngüsü hatayla bitti
		u.shutdownWithin(u.closeWait)
		u.tray.Remove()
	}
	return nil
}

func registerMessage(name string) uint32 {
	r, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(wide(name))))
	return uint32(r)
}

// newUI gizli pencereyi ve denetimleri kurar; tepsiye, kısayola ve mikrofona dokunmaz.
func newUI(a *app.App) (*ui, error) {
	u := &ui{app: a, ctl: map[int]uintptr{}, dpi: 96, closeWait: closeTimeout, pages: pages{microphones: a.Microphones, install: a.InstallModel}}
	u.showTop = func(hwnd, cmd uintptr) { procShowWindow.Call(hwnd, cmd) }
	u.toFront = func() {
		procSetForegroundWindow.Call(u.hwnd)
		procSetFocus.Call(u.ctl[idTabs])
	}
	u.soundPage = soundPage{sounds: newSounds(a.Home()), playFile: a.PlayFile, makeSpeech: a.Speak, shownKeep: -1}
	u.confirm = func(text string) bool {
		return messageBox(u.hwnd, u.t("app.name"), text, 0x4|0x30|0x100) == 6 // Hayır seçili; yalnız Evet onaydır
	}
	u.savePath = func(suggested string) string { return chooseFile(u.hwnd, true, "wav", suggested) }
	u.canAsk = func() bool {
		shown, _, _ := procIsWindowVisible.Call(u.hwnd)
		enabled, _, _ := procIsWindowEnabled.Call(u.hwnd) // soru veya dosya penceresi açıkken 0
		return shown != 0 && enabled != 0
	}
	var prefsErr error
	u.prefs, prefsErr = loadPrefs(a.Home())
	var err error
	if u.texts, err = locales.Load(u.prefs.UILanguage); err != nil {
		return nil, err
	}
	u.dict = dictation{
		stt:    a,
		record: a.Record, // ayarda seçili mikrofon
		send: func(ctx context.Context, t winint.Target, text string) (bool, error) {
			return winint.Deliver(ctx, u.hwnd, t, text)
		},
		notify: func(ev event) { u.post(func() { u.onDictation(ev) }) },
	}

	themeControls()
	icc := [2]uint32{8, 0x8 | 0x1} // ICC_TAB_CLASSES | ICC_LISTVIEW_CLASSES
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
	inst, _, _ := procGetModuleHandle.Call(0)
	icon, _, _ := procLoadIcon.Call(0, uintptr(winint.IconIdle))
	cursor, _, _ := procLoadCursor.Call(0, 32512)
	wc := wndClassEx{proc: wndProc, inst: inst, icon: icon, cursor: cursor, brush: 16, className: wide(className)}
	wc.size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); r == 0 && !errors.Is(err, syscall.Errno(1410)) {
		return nil, fmt.Errorf("pencere sınıfı: %w", err)
	}
	active = u
	useDefault := -0x80000000
	if u.hwnd, err = createWindow(exControlPar, className, u.t("app.name"), wsOverlapped|wsClip, useDefault, 0, minWidth, minHeight, 0, 0); err != nil {
		return nil, fmt.Errorf("pencere: %w", err)
	}
	for _, c := range controls {
		ex := uint32(0)
		if c.class == "EDIT" || c.class == "LISTBOX" || c.class == "SysListView32" {
			ex = exClientEdge
		}
		h, err := createWindow(ex, c.class, "", wsChild|c.style, 0, 0, 10, 10, u.hwnd, uintptr(c.id))
		if err != nil {
			return nil, fmt.Errorf("denetim %d: %w", c.id, err)
		}
		u.ctl[c.id] = h
	}
	for _, id := range []int{idPreview, idText, idWords, idStatus, idLab} {
		send(u.ctl[id], 0xC5 /* EM_LIMITTEXT */, 0, 0)
	}
	u.initSounds()
	setText(u.ctl[idWordsPath], a.WordsFile())
	u.enable(idWordsSave, false) // okunamayan liste ezilmesin; loadWords açar
	// Kayıt göstergesi odağı almaz. Sahibi yoktur: Windows sahipli pencereyi
	// sahibi küçültülünce gizler, mikrofon açıkken gösterge hep görünmelidir.
	if u.overlay, err = createWindow(exNoActivate, "STATIC", "", wsPopup|wsBorder|0x201, 0, 0, 10, 10, 0, 0); err != nil {
		return nil, fmt.Errorf("kayıt göstergesi: %w", err)
	}
	if d, _, _ := procGetDpiForWindow.Call(u.hwnd); d != 0 {
		u.dpi = int(d)
	}
	u.setFont()
	u.initialSize()
	u.retext()
	u.arrange()
	u.setIcons()
	u.setLogo()
	u.showPage(pageDictate)
	u.status(u.t("status.ready"))
	u.dropSample() // önceki çalışma yarıda kesildiyse kalan örnek
	if prefsErr != nil {
		u.fail(prefsErr)
	}
	return u, nil
}

func (u *ui) t(key string, args ...any) string {
	s, ok := u.texts[key]
	if !ok {
		return key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// post fn'i arayüz iş parçacığında çalıştırır; beklemez.
func (u *ui) post(fn func()) {
	u.postMu.Lock()
	u.posted = append(u.posted, fn)
	u.postMu.Unlock()
	procPostMessage.Call(u.hwnd, wmRun, 0, 0)
}

func (u *ui) runPosted() {
	u.postMu.Lock()
	fns := u.posted
	u.posted = nil
	u.postMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

func (u *ui) loop() {
	var m message
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if m.id == wmKeyDown && u.key(m.wparam) {
			continue
		}
		if r, _, _ := procIsDialogMessage.Call(u.hwnd, uintptr(unsafe.Pointer(&m))); r != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// key Tab ve Esc'yi kendisi işler: çok satırlı alan Tab'ı yutar, Esc'de pencereyi kapatır.
func (u *ui) key(vk uintptr) bool {
	down := func(k uintptr) bool { r, _, _ := procGetKeyState.Call(k); return r&0x8000 != 0 }
	switch vk {
	case vkEscape:
		u.cancelAll()
		return true
	case vkTab:
		back := down(vkShift)
		if down(vkCtrl) {
			step := 1
			if back {
				step = pageCount - 1
			}
			u.openPage((u.page + step) % pageCount)
			procSetFocus.Call(u.ctl[idTabs])
			return true
		}
		prev := uintptr(0)
		if back {
			prev = 1
		}
		focus, _, _ := procGetFocus.Call()
		next, _, _ := procGetNextDlgTabItem.Call(u.hwnd, focus, prev)
		procSetFocus.Call(next)
		return true
	}
	return false
}

func (u *ui) handle(hwnd uintptr, msg uint32, wp, lp uintptr) (uintptr, bool) {
	if u.hwnd == 0 || hwnd != u.hwnd {
		return 0, false
	}
	switch msg {
	case wmRun:
		u.runPosted()
	case wmCommand:
		u.command(int(wp&0xFFFF), int(wp>>16&0xFFFF))
	case wmNotify:
		var hdr struct {
			from, id uintptr
			code     int32
		}
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&hdr)), lp, unsafe.Sizeof(hdr))
		if hdr.id == idTabs && hdr.code == -551 { // TCN_SELCHANGE
			u.openPage(int(send(u.ctl[idTabs], 0x130B, 0, 0)))
		}
		if hdr.id == idSoundList {
			u.onSoundList(hdr.code, lp)
		}
	case wmHotkey:
		u.onHotkey()
	case wmTimer:
		switch {
		case wp == soundTimer:
			u.cleanSounds()
		case wp == holdTimer && !winint.KeyDown(u.hotkey.Key):
			u.endHold()
		}
	case wmTray:
		switch lp & 0xFFFF {
		case wmLButtonUp:
			u.open()
		case wmRButtonUp:
			u.trayMenu()
		}
	case wmSize:
		u.arrange()
	case wmGetMinMaxInfo:
		w, h := u.outer(minWidth, minHeight)
		work := workArea()
		size := [2]int32{int32(min(w, int(work.right-work.left))), int32(min(h, int(work.bottom-work.top)))}
		procRtlMoveMemory.Call(lp+24, uintptr(unsafe.Pointer(&size)), 8) // ptMinTrackSize
	case wmDpiChanged:
		var r winRect
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&r)), lp, unsafe.Sizeof(r))
		u.dpi = int(wp & 0xFFFF)
		u.setFont()
		procSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), swpNoZOrder|swpNoActivate)
		u.arrange()
		u.setIcons()
		u.setLogo()
	case wmSysColorChange:
		u.setLogo()
		return 0, false // Windows'un kendi işlemi de sürsün
	case wmClose:
		if !u.trayOK {
			u.quit()
			break
		}
		u.showTop(u.hwnd, showCmd(false))
		if !u.trayHinted {
			u.trayHinted = true
			_ = u.tray.Notify(u.t("app.name"), u.t("status.tray"))
		}
	case wmEndSession:
		if wp != 0 { // oturum kapanıyor: motorlar geride kalmasın
			u.shutdownWithin(u.closeWait)
			u.tray.Remove()
		}
	case wmPowerBroadcast:
		if wp == pbtSuspend {
			u.interrupt(suspendWait) // ileti dönünce bilgisayar uyuyabilir
		}
		return 1, true
	case wmSessionChange:
		switch wp {
		case wtsConsoleDisconnect, wtsRemoteDisconnect, wtsSessionLogoff, wtsSessionLock:
			u.interrupt(0)
		}
	case wmDestroy:
		if u.sessionOK {
			procWTSUnregister.Call(u.hwnd)
			u.sessionOK = false
		}
		procDestroyWindow.Call(u.overlay) // sahibi olmadığından kendiliğinden kapanmaz
		u.freeImages()
		procPostQuitMessage.Call(0)
	default:
		switch {
		case msg == u.msgShow && msg != 0:
			u.open()
		case msg == u.msgTaskbar && msg != 0: // Explorer yeniden başladı
			u.trayOK = u.tray.Add(winint.IconIdle, u.t("app.name")) == nil
			u.showState()
		default:
			return 0, false
		}
	}
	return 0, true
}

func (u *ui) command(id, code int) {
	if id == idModelList && code == 1 { // LBN_SELCHANGE
		u.showModel()
	}
	if code != 0 { // yalnız düğme tıklaması
		return
	}
	switch id {
	case idTranslate:
		u.hint()
	case idInstall:
		u.installModel()
	case idInstallCancel:
		u.tasks.cancel("install")
	case idLabReload:
		u.loadLab()
	case idRecord:
		u.toggle(nil)
	case idRecordCancel:
		u.dict.cancel()
	case idCopy:
		text := getText(u.ctl[idPreview])
		if strings.TrimSpace(text) == "" {
			u.status(u.t("need.text"))
		} else {
			u.run("copy", func(context.Context) func() {
				err := winint.CopyText(u.hwnd, text)
				if err != nil {
					err = core.CodedErrorf(core.CodeClipboardFailed, core.KindInternal, "%w", err)
				}
				return func() { u.done(err, "status.copied") }
			})
		}
	case idSaveText:
		u.saveText()
	case idSpeak:
		u.speak()
	case idSpeakCancel:
		u.tasks.cancel("speech")
	case idPlay:
		if u.spoken == "" {
			u.status(u.t("need.result"))
		} else {
			u.playMade(filepath.Base(u.spoken))
		}
	case idSaveAudio:
		if u.spoken == "" {
			u.status(u.t("need.result"))
		} else {
			u.copySound(filepath.Base(u.spoken), "echoink.wav")
		}
	case idSoundPlay, idSoundStop, idSoundSave, idSoundDelete, idSoundDeleteAll, idSoundKeepSave:
		u.soundCommand(id)
	case idVoiceRecord:
		u.recordSample()
	case idVoicePlay, idVoiceRename, idVoiceRemove, idVoiceAdd, idVoiceFile:
		u.voiceCommand(id)
	case idWordsSave:
		u.saveWords()
	case idWordsReload:
		u.loadWords(true)
	case idSaveSettings:
		u.saveSettings()
	case idResetSettings:
		if messageBox(u.hwnd, u.t("app.name"), u.t("confirm.reset"), 0x4|0x30|0x100) == 6 {
			u.resetSettings()
		}
	case idCheck:
		u.check()
	}
}

// --- Yazdırma ---

// startDictation profil örneği kaydedilirken mikrofonu ikinci kez açmaz.
func (u *ui) startDictation(target *winint.Target) bool {
	u.watchSession()
	if u.stopSample != nil || !u.dict.start(target, u.checked(idTranslate)) {
		u.status(u.t("status.busy"))
		return false
	}
	u.enable(idTranslate, false) // işaret süren kaydı gösterir; bitince showState açar
	return true
}

func (u *ui) toggle(target *winint.Target) {
	switch u.dict.current() {
	case idle:
		u.startDictation(target)
	case preparing, recording:
		u.dict.stop()
	default:
		u.status(u.t("status.busy"))
	}
}

func (u *ui) onHotkey() {
	var target *winint.Target
	if t := winint.CurrentTarget(); u.prefs.AutoPaste && t.Window != 0 && int(t.Process) != os.Getpid() {
		target = &t
	}
	if u.prefs.Mode == modeToggle {
		u.toggle(target)
		return
	}
	if !u.holding && u.startDictation(target) {
		u.holding = true
		if r, _, _ := procSetTimer.Call(u.hwnd, holdTimer, holdPeriod, 0); r == 0 {
			u.endHold() // bırakma algılanamazsa mikrofon açık kalmasın
		}
	}
}

func (u *ui) endHold() {
	procKillTimer.Call(u.hwnd, holdTimer)
	if u.holding {
		u.holding = false
		u.dict.stop()
	}
}

// cancelAll model indirmesine dokunmaz: iptal edilen indirme baştan başlar, bu
// yüzden yalnız kendi düğmesi ve çıkış durdurur.
func (u *ui) cancelAll() {
	u.dict.cancel()
	u.tasks.cancel("speech")
	u.tasks.cancel("sample")
}

// interrupt kullanıcı ekran başından ayrılınca (kilit, uyku, oturum değişimi)
// mikrofonu kapatır ve kaydı atar. Süren iş yoksa bir şey yapmaz. wait
// mikrofonun kapanması için beklenecek en uzun süredir.
func (u *ui) interrupt(wait time.Duration) {
	if u.dict.current() == idle && u.stopSample == nil {
		return
	}
	u.dict.interrupt()
	u.tasks.stop("sample", errInterrupted)
	u.endHold()
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if u.dict.current() == idle && !u.tasks.active("sample") {
			return
		}
	}
}

// showInterrupted kaydın neden durduğunu dönen kullanıcıya gösterir. Tepsi
// bildirimi kilitliyken kaçabileceği için pencere de açılır.
func (u *ui) showInterrupted() {
	u.notice(u.t("status.interrupted"))
	u.reveal()
}

// watchSession kilit ve oturum bildirimini ister. Windows açılışında oturum
// hizmeti hazır olmayabilir; bu yüzden her kayıttan önce yeniden denenir.
func (u *ui) watchSession() {
	if u.sessionOK || u.registerSession == nil {
		return
	}
	if err := u.registerSession(u.hwnd); err != nil {
		if !u.sessionWarned {
			u.sessionWarned = true
			u.notice(u.t("status.no_lock_watch"))
		}
		return
	}
	u.sessionOK = true
}

// showState o anki kaydı düğmelerde, tepside ve göstergede birlikte gösterir.
func (u *ui) showState() {
	s, sampling := u.dict.current(), u.stopSample != nil
	key := map[state]string{preparing: "status.preparing", recording: "status.recording", waiting: "status.stt_queued", transcribing: "status.transcribing"}[s]
	if sampling {
		key = "status.sampling"
	}
	icon, tip, label, sample := winint.IconIdle, u.t("app.name"), u.t("dictate.start"), u.t("voices.record")
	if key != "" {
		icon, tip = winint.IconWorking, u.t(key)
		if !sampling && u.checked(idTranslate) {
			tip += u.t("status.translate_mark")
		}
		setText(u.overlay, tip)
		u.status(tip)
	}
	if s == recording || sampling {
		icon = winint.IconRecording
	}
	if s == preparing || s == recording {
		label = u.t("dictate.stop")
	}
	if sampling {
		sample = u.t("voices.record_stop")
		u.status(u.t("status.sampling") + "\n" + u.t("voices.record_help"))
	}
	setText(u.ctl[idRecord], label)
	setText(u.ctl[idVoiceRecord], sample)
	u.enable(idRecord, s != waiting && s != transcribing && !sampling)
	u.enable(idRecordCancel, s != idle)
	u.enable(idTranslate, s == idle)
	u.showTop(u.overlay, showCmd(key != ""))
	if u.trayOK {
		_ = u.tray.Set(icon, tip)
	}
}

// onDictation kuyruktan gelir: olay eski bir kayda ait olabilir ve bu arada yeni
// kayıt başlamış olabilir. Bu yüzden kaydın durumu olaydan değil dict'ten alınır.
func (u *ui) onDictation(ev event) {
	if ev.State != idle {
		u.showState()
		return
	}
	if u.dict.current() == idle {
		u.endHold()
	}
	defer u.showState() // sonucun iletisi bu arada başlayan kaydı gizlemesin
	switch {
	case errors.Is(ev.Err, errInterrupted):
		u.showInterrupted()
		return
	case errors.Is(ev.Err, errTooShort):
		u.notice(u.t("status.short"))
		return
	case ev.Err != nil:
		u.notice(u.fail(ev.Err))
		u.offerModel(ev.Err)
		return
	}
	setText(u.ctl[idPreview], ev.Text)
	msg := u.t("status.preview")
	switch {
	case errors.Is(ev.SendErr, winint.ErrPartial):
		msg = u.t("status.partial", u.why(ev.SendErr))
	case ev.SendErr != nil:
		msg = u.t("status.kept", u.why(ev.SendErr))
	case ev.Sent && ev.ClipLost:
		msg = u.t("status.clip_lost")
	case ev.Sent:
		msg = u.t("status.pasted")
	}
	u.status(u.withNotices(msg, ev.Notices))
	if !ev.Sent { // metin önizlemede: pencereyi odağı almadan göster
		u.showPage(pageDictate)
		u.reveal()
	}
	if ev.SendErr != nil {
		u.notice(msg)
	}
}

func (u *ui) why(err error) string {
	switch {
	case errors.Is(err, errInterrupted):
		return u.t("why.interrupted")
	case errors.Is(err, winint.ErrTargetChanged):
		return u.t("why.changed")
	case errors.Is(err, winint.ErrElevated):
		return u.t("why.elevated")
	case errors.Is(err, winint.ErrKeysHeld):
		return u.t("why.keys")
	case errors.Is(err, context.Canceled):
		return u.t("status.canceled")
	}
	return err.Error()
}

func (u *ui) saveText() {
	text := getText(u.ctl[idPreview])
	if strings.TrimSpace(text) == "" {
		u.status(u.t("need.text"))
		return
	}
	path := chooseFile(u.hwnd, true, "txt", "echoink.txt")
	if path == "" {
		return
	}
	u.run("files", func(context.Context) func() {
		err := core.WriteFileAtomic(path, []byte(strings.ReplaceAll(text, "\n", "\r\n")))
		return func() { u.done(err, "status.saved", path) }
	})
}

// --- Seslendirme ---

func (u *ui) speak() {
	text := getText(u.ctl[idText])
	if strings.TrimSpace(text) == "" {
		u.status(u.t("need.text"))
		return
	}
	if u.settings.TTSDevice == "cpu" &&
		messageBox(u.hwnd, u.t("app.name"), u.t("confirm.cpu", app.CPUWarningText(u.prefs.UILanguage)), 0x4|0x30|0x100) != 6 {
		return
	}
	voice := app.BuiltinVoice
	if i := u.selected(idSpeakVoice); i > 0 {
		voice = u.usable()[i-1]
	}
	req := app.TTSRequest{Text: text, Voice: voice, Language: pick(voiceLangs, u.selected(idSpeakLang))}
	dir, name := u.sounds.dir(), soundName(time.Now())
	req.Output = filepath.Join(dir, name)
	req.Progress = func(p app.Progress) {
		u.post(func() {
			switch p.Stage {
			case app.StageQueued:
				u.status(u.t("status.queued"))
			case app.StageStarting:
				u.status(u.t("status.starting"))
			case app.StageLoading:
				u.status(u.t("status.loading"))
			case app.StageGenerating:
				u.status(u.t("status.generating", p.Chunk, p.Chunks))
			}
		})
	}
	release := u.sounds.hold(name) // üretilirken silinmesin
	started := u.run("speech", func(ctx context.Context) func() {
		defer release()
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return func() { u.showSpeech(); u.fail(err) }
		}
		res, err := u.makeSpeech(ctx, req)
		return func() {
			u.showSpeech()
			if core.KindOf(err) == core.KindNotReady && !u.app.SpeechInstalled() {
				u.status(u.t("speak.not_installed"))
				return
			}
			if err != nil {
				u.fail(err)
				return
			}
			u.spoken = res.Output
			u.status(u.withNotices(u.t("status.spoken", res.Audio.Seconds(), res.Output), res.Notices))
			u.refreshSounds()
		}
	})
	if !started {
		release()
	}
	u.showSpeech()
}

// showSpeech düğmeleri süren seslendirme veya çalmaya göre açıp kapatır.
func (u *ui) showSpeech() {
	busy := u.tasks.active("speech")
	u.enable(idSpeakCancel, busy)
	u.enable(idSpeak, !busy)
	if !busy {
		u.playing = ""
	}
	u.showSounds()
}

func (u *ui) play(fn func(context.Context) error) bool {
	if u.stopSample != nil { // çalan ses örnek kaydına karışır
		u.status(u.t("status.busy"))
		return false
	}
	started := u.run("speech", func(ctx context.Context) func() {
		err := fn(ctx)
		return func() { u.showSpeech(); u.done(err, "status.played") }
	})
	u.showSpeech()
	if started {
		u.status(u.t("status.playing"))
	}
	return started
}

// --- Ses profilleri ---

// sampleFile uygulamada kaydedilen örneğin geçici dosyasıdır. Profil eklenince,
// başka örnek seçilince ve çıkışta silinir.
func (u *ui) sampleFile() string {
	return filepath.Join(u.app.Home(), "temp", "desktop-sample.wav")
}

// newSampleFile süren örnek kaydının dosyasıdır; kayıt başarılı olunca
// sampleFile'ın yerine geçer, böylece başarısız kayıt eski örneği silmez.
func (u *ui) newSampleFile() string {
	return filepath.Join(u.app.Home(), "temp", "desktop-sample-new.wav")
}

// removeSamples iki dosyayı da siler. Önce yenisi: arada ad değişirse örnek
// sampleFile olarak yakalanır.
func (u *ui) removeSamples() error {
	var errs []error
	for _, p := range []string{u.newSampleFile(), u.sampleFile()} {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (u *ui) dropSample() {
	if err := u.removeSamples(); err != nil {
		u.fail(err)
	}
}

// setSample eklenecek örneği değiştirir. İzin her örnek için yeniden işaretlenir.
func (u *ui) setSample(path string, length time.Duration) {
	if path != u.sampleFile() {
		u.dropSample()
	}
	u.voiceFile, u.sampleLen = path, length
	u.setChecked(idConsent, false)
	u.showSample()
}

func (u *ui) showSample() {
	text := u.voiceFile
	switch text {
	case "":
		text = u.t("voices.nofile")
	case u.sampleFile():
		text = u.t("voices.recorded", u.sampleLen.Seconds())
	}
	setText(u.ctl[idVoiceFileName], text)
}

// recordSample düğmeye ilk basışta mikrofonu açar, ikincide kaydı bitirir.
func (u *ui) recordSample() {
	if u.stopSample != nil {
		u.stopSample()
		return
	}
	if u.dict.current() != idle || u.tasks.active("speech") || u.tasks.active("voices") {
		u.status(u.t("status.busy"))
		return
	}
	u.watchSession()
	stop, path := make(chan struct{}), u.newSampleFile()
	started := u.run("sample", func(ctx context.Context) func() {
		clip, err := u.dict.record(ctx, stop, voice.MaxSample)
		if err == nil && ctx.Err() != nil { // kayıt biterken iptal edildi
			err = core.ContextError(ctx)
		}
		if err == nil {
			err = clip.Check()
		}
		short := err == nil && clip.Duration() < voice.MinSample
		if err == nil && !short {
			if err = os.MkdirAll(filepath.Dir(path), 0o700); err == nil {
				err = os.WriteFile(path, audio.EncodeWAV(clip), 0o600)
			}
		}
		cut := errors.Is(context.Cause(ctx), errInterrupted)
		return func() {
			u.stopSample = nil
			if err == nil && !short && !cut {
				err = os.Rename(path, u.sampleFile()) // eski örnek ancak şimdi silinir
			}
			if err != nil || cut {
				_ = os.Remove(path)
			}
			u.showState()
			switch {
			case cut:
				u.showInterrupted()
			case err != nil:
				u.notice(u.fail(err))
			case short:
				u.notice(u.t("status.sample_short", clip.Duration().Seconds()))
			default:
				u.setSample(u.sampleFile(), clip.Duration())
				u.status(u.t("status.sampled"))
			}
		}
	})
	if started {
		u.stopSample = sync.OnceFunc(func() { close(stop) })
		u.showState()
	}
}

func (u *ui) voiceCommand(id int) {
	if id == idVoiceFile {
		if u.stopSample != nil || u.tasks.active("voices") {
			u.status(u.t("status.busy"))
		} else if p := chooseFile(u.hwnd, false, "wav", ""); p != "" {
			u.setSample(p, 0)
		}
		return
	}
	name := strings.TrimSpace(getText(u.ctl[idVoiceName]))
	if id == idVoiceAdd {
		req := app.NewVoice{
			Name: name, Language: pick(voiceLangs, u.selected(idVoiceLang)), Sample: u.voiceFile,
			Consent: u.checked(idConsent), ConsentLanguage: u.prefs.UILanguage, // ekrandaki beyanın dili
		}
		switch {
		case name == "":
			u.status(u.t("need.name"))
		case u.stopSample != nil: // eski örnek biraz sonra değişebilir
			u.status(u.t("status.busy"))
		case req.Sample == "":
			u.status(u.t("need.file"))
		case !req.Consent:
			u.status(u.t("need.consent"))
		default:
			u.changeVoices("status.voice_added", func() ([]core.Notice, error) { _, err := u.app.AddVoice(req); return nil, err }, func() {
				setText(u.ctl[idVoiceName], "")
				u.setSample("", 0)
			})
		}
		return
	}
	i := u.selected(idVoiceList)
	if i < 0 || i >= len(u.voices) {
		u.status(u.t("need.voice"))
		return
	}
	v := u.voices[i].Name
	switch id {
	case idVoicePlay:
		u.play(func(ctx context.Context) error { return u.app.PlayVoice(ctx, v) })
	case idVoiceRename:
		if name == "" {
			u.status(u.t("need.name"))
			return
		}
		u.changeVoices("status.voice_renamed", func() ([]core.Notice, error) {
			_, notices, err := u.app.RenameVoiceNotices(v, name)
			return notices, err
		}, nil)
	case idVoiceRemove:
		if messageBox(u.hwnd, u.t("app.name"), u.t("confirm.remove", v), 0x4|0x30|0x100) == 6 { // YESNO, varsayılan Hayır
			u.changeVoices("status.voice_removed", func() ([]core.Notice, error) { return u.app.RemoveVoiceNotices(v) }, nil)
		}
	}
}

func (u *ui) changeVoices(okKey string, change func() ([]core.Notice, error), after func()) {
	u.run("voices", func(context.Context) func() {
		notices, err := change()
		list, listErr := u.app.Voices()
		s, setErr := u.app.Settings()
		return func() {
			if listErr == nil {
				u.voices = list
			}
			if setErr == nil {
				u.settings.Voice = s.Voice // silinen veya adı değişen profil ayarı da değiştirir
			}
			u.fillVoices()
			// Ayar okunamasa da profil değişti; bunu uyarılar anlatır.
			if err := errors.Join(err, listErr); err != nil {
				u.fail(err)
				return
			}
			u.status(u.withNotices(u.t(okKey), notices))
			if after != nil {
				after()
			}
		}
	})
}

// usable seslendirmede seçilebilen profillerin adlarıdır.
func (u *ui) usable() []string {
	var names []string
	for _, v := range u.voices {
		if v.Problem == "" {
			names = append(names, v.Name)
		}
	}
	return names
}

func (u *ui) fillVoices() {
	h := u.ctl[idVoiceList]
	send(h, 0x184 /* LB_RESETCONTENT */, 0, 0)
	for _, v := range u.voices {
		text := fmt.Sprintf("%s – %s – %s", v.Name, u.t("lang."+v.Language), v.Created.Local().Format("2006-01-02"))
		if v.Problem != "" {
			text = u.t("voices.broken", v.Name)
		}
		sendText(h, 0x180 /* LB_ADDSTRING */, 0, text)
	}
	names := u.usable()
	u.fill(idSpeakVoice, append([]string{u.t("speak.builtin")}, names...), slices.Index(names, u.settings.Voice)+1)
}

// --- Kelime listesi ---

// loadWords listeyi dosyadan okur; report ise sonucu durum alanına yazar.
func (u *ui) loadWords(report bool) {
	u.run("words", func(context.Context) func() {
		words, err := u.app.Words()
		return func() {
			u.enable(idWordsSave, err == nil)
			if err != nil {
				u.fail(err)
				return
			}
			setText(u.ctl[idWords], strings.Join(words, "\n"))
			if report {
				u.status(u.t("status.words_loaded", len(words)))
			}
		}
	})
}

func (u *ui) saveWords() {
	var words []string
	for _, w := range strings.Split(getText(u.ctl[idWords]), "\n") {
		if w = strings.TrimSpace(w); w != "" && !slices.Contains(words, w) {
			words = append(words, w)
		}
	}
	u.run("words", func(context.Context) func() {
		err := u.app.SaveWords(words)
		return func() {
			_, unsupported, overflow := stt.WordPrompt(words)
			u.done(err, "status.words_saved", len(words), len(unsupported), len(overflow))
		}
	})
}

// --- Ayarlar ---

// load kayıtlı ayarları ve profilleri arka planda okur.
func (u *ui) load() {
	u.run("settings", func(context.Context) func() {
		s, err := u.app.Settings()
		list, listErr := u.app.Voices()
		return func() {
			if err == nil {
				u.settings = s
			}
			u.voices = list
			u.fillAll()
			switch {
			case err != nil:
				u.status(u.fail(err) + "\n" + u.t("settings.reset_help"))
			case listErr != nil:
				u.fail(listErr)
			}
		}
	})
	u.loadModels(false)
	u.loadWords(false)
	u.loadMics()
}

// loadModels model listesini doldurur; report ise sonucu durum alanına yazar.
func (u *ui) loadModels(report bool) {
	u.run("models", func(ctx context.Context) func() {
		models, err := u.app.Models(ctx)
		var engines []app.EngineStatus
		if err == nil && report {
			engines, err = u.app.Engines(ctx)
		}
		return func() {
			if err != nil {
				u.modelsErr = err
				u.showModel()
				if report {
					u.fail(err)
				}
				return
			}
			u.models, u.catalog, u.modelsErr = nil, nil, nil
			var lines []string
			add := func(name, state, detail string) {
				if detail != "" {
					state += " – " + detail
				}
				lines = append(lines, name+": "+state)
			}
			for _, e := range engines {
				if e.Ready {
					add(e.Name, u.t("check.ready"), "")
				} else {
					add(e.Name, u.t("check.missing"), e.Detail)
				}
			}
			for _, m := range models {
				if m.Engine == "whisper.cpp" {
					u.models = append(u.models, m.Name)
					m.Ready = m.Ready || u.installed[m.Name]
					u.catalog = append(u.catalog, m)
				}
				if m.Ready {
					m.Detail = ""
				}
				add(m.Name, u.modelState(m), m.Detail)
			}
			u.installed = nil
			u.fillModels()
			u.fillCatalog()
			if report {
				u.status(strings.Join(lines, "\n"))
			}
		}
	})
}

func (u *ui) check() {
	u.status(u.t("status.checking"))
	u.loadModels(true)
}

func (u *ui) fillModels() {
	if current := pick(u.models, u.selected(idModel)); current == "" && u.settings.STTModel != "" && !slices.Contains(u.models, u.settings.STTModel) {
		u.models = append(u.models, u.settings.STTModel)
	}
	u.fill(idModel, u.models, slices.Index(u.models, u.settings.STTModel))
}

// fillAll dile veya ayara bağlı bütün seçimleri kayıtlı değerlere getirir.
func (u *ui) fillAll() {
	names := func(prefix string, keys []string) []string {
		var out []string
		for _, k := range keys {
			out = append(out, u.t(prefix+k))
		}
		return out
	}
	u.fill(idLang, names("lang.", speechLangs), slices.Index(speechLangs, u.settings.Language))
	u.fill(idSpeakLang, names("lang.", voiceLangs), max(0, slices.Index(voiceLangs, u.settings.Language)))
	u.fill(idVoiceLang, names("lang.", voiceLangs), max(0, slices.Index(voiceLangs, u.settings.Language)))
	u.fill(idDevice, names("device.", devices), slices.Index(devices, u.settings.TTSDevice))
	u.fill(idMode, names("mode.", modes), slices.Index(modes, u.prefs.Mode))
	u.fill(idUI, names("lang.", locales.Languages), slices.Index(locales.Languages, u.prefs.UILanguage))
	setText(u.ctl[idHotkey], u.prefs.Hotkey)
	u.setChecked(idAutoPaste, u.prefs.AutoPaste)
	u.setChecked(idAutostart, winint.AutostartEnabled())
	u.fillModels()
	u.fillCatalog()
	u.fillMics(u.settings.Microphone)
	u.fillThreads()
	u.fillVoices()
}

func (u *ui) saveSettings() {
	p := prefs{
		UILanguage: pick(locales.Languages, u.selected(idUI)), Hotkey: getText(u.ctl[idHotkey]),
		Mode: pick(modes, u.selected(idMode)), AutoPaste: u.checked(idAutoPaste),
	}
	h, err := winint.ParseHotkey(p.Hotkey)
	if err != nil {
		u.status(u.t("hotkey.invalid"))
		return
	}
	p.Hotkey = h.String()
	language, device := pick(speechLangs, u.selected(idLang)), pick(devices, u.selected(idDevice))
	model := pick(u.models, u.selected(idModel))
	autostart := u.checked(idAutostart)
	mic, threads := u.selected(idMic), u.selected(idThreads)
	mics := u.mics
	u.run("settings", func(context.Context) func() {
		// Yalnız ekrandaki alanlar değişir; CLI'nın bu arada yazdığı diğerleri korunur.
		s, err := u.app.UpdateSettings(func(s *app.Settings) {
			s.Language, s.TTSDevice = language, device
			if model != "" {
				s.STTModel = model
			}
			if mic >= 0 && mic < len(mics) {
				s.Microphone = mics[mic].ID
			}
			if threads >= 0 { // sıra sayının kendisidir, 0 otomatiktir
				s.STTThreads = threads
			}
		})
		if err == nil {
			err = savePrefs(u.app.Home(), p)
		}
		if err == nil && autostart != winint.AutostartEnabled() {
			var exe string
			if exe, err = os.Executable(); err == nil {
				err = winint.SetAutostart(autostart, exe)
			}
		}
		return func() {
			if err != nil {
				u.fail(err)
				return
			}
			u.settings = s
			u.applyPrefs(p)
		}
	})
}

// resetSettings motor ayarlarını varsayılana döndürür; kullanıcı onayladıktan
// sonra çağrılır.
func (u *ui) resetSettings() {
	u.run("settings", func(context.Context) func() {
		s, backup, err := u.app.ResetSettings()
		return func() {
			if err != nil {
				u.fail(err)
				return
			}
			u.settings = s
			u.fillAll()
			msg := u.t("status.settings_reset")
			if backup != "" {
				msg += "\n" + u.t("status.settings_backup", backup)
			}
			u.status(msg)
		}
	})
}

// setPrefs dil değişince izin işaretini kaldırır: kullanıcı yeni dildeki beyanı
// görmeden onaylamış sayılmaz.
func (u *ui) setPrefs(p prefs) {
	if texts, err := locales.Load(p.UILanguage); err == nil {
		u.texts = texts
	}
	if p.UILanguage != u.prefs.UILanguage {
		u.setChecked(idConsent, false)
	}
	u.prefs = p
}

func (u *ui) applyPrefs(p prefs) {
	u.setPrefs(p)
	u.endHold()
	u.status(u.t("status.settings_saved"))
	u.bindHotkey() // çakışma varsa durum yazısını değiştirir
	u.retext()
	u.fillAll()
}

func (u *ui) bindHotkey() {
	if u.hotkeyOK {
		winint.UnregisterHotkey(u.hwnd)
	}
	h, err := winint.ParseHotkey(u.prefs.Hotkey)
	if err == nil {
		err = winint.RegisterHotkey(u.hwnd, h)
	}
	u.hotkey, u.hotkeyOK = h, err == nil
	switch {
	case errors.Is(err, winint.ErrHotkeyTaken):
		u.notice(u.t("hotkey.taken", u.prefs.Hotkey))
	case err != nil:
		u.notice(u.fail(err))
	}
	u.hint()
}

func (u *ui) hint() {
	text := u.t("dictate.hint_toggle", u.prefs.Hotkey)
	switch {
	case !u.hotkeyOK:
		text = u.t("dictate.hint_none")
	case u.prefs.Mode == modeHold:
		text = u.t("dictate.hint_hold", u.prefs.Hotkey)
	}
	if u.checked(idTranslate) {
		text += "\n" + u.t("dictate.translate_on")
	}
	setText(u.ctl[idHint], text)
}

// --- Tepsi ve kapanış ---

func (u *ui) trayMenu() {
	const open, record, cancel, exit = 1, 2, 3, 4
	s := u.dict.current()
	label := u.t("tray.start")
	if s == preparing || s == recording {
		label = u.t("tray.stop")
	}
	switch winint.ShowMenu(u.hwnd, []winint.MenuItem{
		{ID: open, Text: u.t("tray.open")}, {},
		{ID: record, Text: label, Disabled: s == waiting || s == transcribing || u.stopSample != nil || u.quitting},
		{ID: cancel, Text: u.t("tray.cancel")}, {},
		{ID: exit, Text: u.t("tray.exit"), Disabled: u.quitting},
	}) {
	case open:
		u.open()
	case record:
		u.toggle(nil)
	case cancel:
		u.cancelAll()
	case exit:
		u.quit()
	}
}

func (u *ui) open() {
	u.showTop(u.hwnd, 9) // SW_RESTORE
	u.toFront()
	u.askSounds(true)
	u.cleanSounds() // saat sorusu pencere açılana kadar beklemiş olabilir
}

func (u *ui) quit() {
	if u.quitting {
		return
	}
	u.quitting = true
	u.endHold()
	if u.hotkeyOK {
		winint.UnregisterHotkey(u.hwnd)
		u.hotkeyOK = false
	}
	u.status(u.t("status.closing"))
	go func() {
		u.shutdownWithin(u.closeWait)
		u.post(func() {
			u.tray.Remove()
			procDestroyWindow.Call(u.hwnd)
		})
	}()
}

// shutdownWithin kapanışı en çok limit kadar bekler. Takılan iş uygulamayı açık
// tutmaz: süreç bitince Windows motorları Job Object ile kapatır.
func (u *ui) shutdownWithin(limit time.Duration) {
	done := make(chan struct{})
	go func() { u.shutdown(); close(done) }()
	select {
	case <-done:
	case <-time.After(limit):
		_ = u.removeSamples()
	}
}

// shutdown süren işleri iptal eder ve uygulamanın başlattığı motorları kapatır.
// Beklemeden önce hepsi iptal edilir; biri takılırsa diğerleri çalışmayı sürdürmez.
// CLI bağlantısı App'ten önce kapanır: gelen işler kapanmış App'e düşmez.
func (u *ui) shutdown() {
	u.dict.abort()
	u.tasks.abort()
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		if u.srv != nil {
			_ = u.srv.Close()
		}
	}()
	u.dict.close()
	u.tasks.close()
	_ = u.removeSamples()
	<-closed
	_ = u.app.Close()
}

// --- Yardımcılar ---

// run işi arka planda yapar, döndürdüğü işlevi arayüzde çalıştırır.
func (u *ui) run(name string, fn func(context.Context) func()) bool {
	ok := u.tasks.start(name, fn, u.post)
	if !ok && !u.quitting {
		u.status(u.t("status.busy"))
	}
	return ok
}

func (u *ui) status(s string) { setText(u.ctl[idStatus], s) }

// reveal pencereyi odağı almadan gösterir; küçültülmüşse geri açar.
func (u *ui) reveal() {
	if r, _, _ := procIsIconic.Call(u.hwnd); r != 0 {
		u.showTop(u.hwnd, 4) // SW_SHOWNOACTIVATE
	} else {
		u.showTop(u.hwnd, showCmd(true))
	}
	procSetWindowPos.Call(u.hwnd, 0, 0, 0, 0, 0, swpNoMoveSize|swpNoActivate)
}

// notice pencere görünmese de kullanıcıya ulaşır; transkript içermez.
func (u *ui) notice(s string) {
	u.status(s)
	if u.trayOK {
		_ = u.tray.Notify(u.t("app.name"), s)
	}
}

// errText kodu bilinen hatayı arayüz dilinde anlatır; bilinmeyende servisin
// iletisini gösterir.
func (u *ui) errText(err error) string {
	kind := core.KindOf(err)
	if kind == core.KindCanceled {
		return u.t("status.canceled")
	}
	if s, ok := u.texts["code."+core.CodeOf(err)]; ok {
		return s
	}
	return u.t("error."+string(kind)) + ": " + err.Error()
}

// withNotices uyarıları iletinin altına ekler; bilinmeyen kodda servis iletisi kalır.
func (u *ui) withNotices(msg string, list []core.Notice) string {
	for _, n := range list {
		s, ok := u.texts["notice."+n.Code]
		if !ok {
			s = n.Message
		}
		msg += "\n" + s
	}
	return msg
}

func (u *ui) fail(err error) string {
	msg := u.errText(err)
	u.status(msg)
	return msg
}

func (u *ui) done(err error, key string, args ...any) {
	if err != nil {
		u.fail(err)
		return
	}
	u.status(u.t(key, args...))
}

func pick(values []string, i int) string {
	if i < 0 || i >= len(values) {
		return ""
	}
	return values[i]
}

func (u *ui) enable(id int, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	// Odaklı denetim kapatılırsa klavye odağı kaybolur; önce taşınır.
	if focus, _, _ := procGetFocus.Call(); !on && focus == u.ctl[id] {
		procSetFocus.Call(u.ctl[idTabs])
	}
	procEnableWindow.Call(u.ctl[id], v)
}

func (u *ui) fill(id int, items []string, sel int) {
	h := u.ctl[id]
	send(h, 0x14B /* CB_RESETCONTENT */, 0, 0)
	for _, s := range items {
		sendText(h, 0x143 /* CB_ADDSTRING */, 0, s)
	}
	send(h, 0x14E /* CB_SETCURSEL */, uintptr(sel), 0)
}

func (u *ui) selected(id int) int {
	msg := uint32(0x147) // CB_GETCURSEL
	if id == idVoiceList || id == idModelList {
		msg = 0x188 // LB_GETCURSEL
	}
	return int(int32(send(u.ctl[id], msg, 0, 0)))
}

func (u *ui) checked(id int) bool { return send(u.ctl[id], 0xF0, 0, 0) == 1 }

func (u *ui) setChecked(id int, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	send(u.ctl[id], 0xF1, v, 0)
}

// retext bütün sabit metinleri seçili dile çevirir.
func (u *ui) retext() {
	for _, c := range controls {
		if c.key != "" {
			setText(u.ctl[c.id], u.t(c.key))
		}
	}
	setText(u.ctl[idConsent], app.ConsentText(u.prefs.UILanguage))
	u.showSample()
	u.fillCatalog()
	u.showLab()
	u.retextSounds()
	tabs :=u.ctl[idTabs]
	send(tabs, 0x1309 /* TCM_DELETEALLITEMS */, 0, 0)
	for i, key := range []string{"tab.dictate", "tab.speak", "tab.sounds", "tab.voices", "tab.words", "tab.models", "tab.settings", "tab.lab"} {
		item := struct {
			mask, state, stateMask uint32
			text                   *uint16
			max, image             int32
			param                  uintptr
		}{mask: 1, text: wide(u.t(key))}
		procSendMessage.Call(tabs, 0x133E /* TCM_INSERTITEMW */, uintptr(i), uintptr(unsafe.Pointer(&item)))
	}
	send(tabs, 0x130C /* TCM_SETCURSEL */, uintptr(u.page), 0)
	u.showSpeech()
	u.hint()
	u.showState() // süren kaydın düğme yazısı korunur
}

func (u *ui) showPage(page int) {
	if page < 0 || page >= pageCount {
		return
	}
	u.page = page
	send(u.ctl[idTabs], 0x130C, uintptr(page), 0)
	for _, c := range controls {
		showWindow(u.ctl[c.id], c.page == pageAll || c.page == page)
	}
}

func (u *ui) px(v int) int { return v * u.dpi / 96 }

func (u *ui) setFont() {
	old := u.font
	u.font, _, _ = procCreateFont.Call(uintptr(-u.px(14)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	for _, h := range u.ctl {
		send(h, wmSetFont, u.font, 1)
	}
	send(u.overlay, wmSetFont, u.font, 1)
	if old != 0 {
		procDeleteObject.Call(old)
	}
}

func workArea() winRect {
	var r winRect
	procSystemParametersInfo.Call(0x30 /* SPI_GETWORKAREA */, 0, uintptr(unsafe.Pointer(&r)), 0)
	return r
}

// outer iç boyutu (96 DPI) pencerenin piksel dış boyutuna çevirir.
func (u *ui) outer(w, h int) (int, int) {
	r := winRect{right: int32(u.px(w)), bottom: int32(u.px(h))}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), wsOverlapped, 0, exControlPar, uintptr(u.dpi))
	return int(r.right - r.left), int(r.bottom - r.top)
}

func (u *ui) initialSize() {
	w, h := u.outer(680, 540)
	a := workArea()
	aw, ah := int(a.right-a.left), int(a.bottom-a.top)
	w, h = min(w, aw), min(h, ah)
	procSetWindowPos.Call(u.hwnd, 0, uintptr(int(a.left)+(aw-w)/2), uintptr(int(a.top)+(ah-h)/2), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
}

func (u *ui) arrange() {
	var r winRect
	procGetClientRect.Call(u.hwnd, uintptr(unsafe.Pointer(&r)))
	if r.right == 0 || len(u.ctl) != len(controls) {
		return
	}
	places := layout(int(r.right)*96/u.dpi, int(r.bottom)*96/u.dpi)
	for _, c := range controls {
		p := places[c.id]
		if c.class == "COMBOBOX" {
			p.h += 220 // açılan listenin yüksekliği
		}
		procSetWindowPos.Call(u.ctl[c.id], 0, uintptr(u.px(p.x)), uintptr(u.px(p.y)), uintptr(u.px(p.w)), uintptr(u.px(p.h)), swpNoZOrder|swpNoActivate)
	}
	u.sizeSoundColumns()
	a := workArea()
	w, h := u.px(480), u.px(40)
	procSetWindowPos.Call(u.overlay, 0, uintptr(int(a.left+a.right)/2-w/2), uintptr(int(a.bottom)-h-u.px(24)), uintptr(w), uintptr(h), swpNoZOrder|swpNoActivate)
}

// ShowError pencere açılamadan oluşan hatayı gösterir.
func ShowError(err error) { messageBox(0, "Echoink", err.Error(), 0x10) }
