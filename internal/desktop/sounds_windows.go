package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"echoink/internal/app"
	"echoink/internal/core"
)

const (
	soundTimer  = 2
	soundPeriod = 10 * time.Minute // süresi dolan sesler bu aralıkla aranır
)

// soundPage Sesler sayfasının ve otomatik silmenin durumudur. confirm, savePath,
// canAsk, playFile ve makeSpeech testte pencere açmamak, ses çalmamak ve motoru
// çalıştırmamak için değiştirilir.
type soundPage struct {
	sounds     *sounds
	confirm    func(text string) bool
	savePath   func(suggested string) string // vazgeçilirse boş
	canAsk     func() bool                   // pencere görünüyor ve üstünde başka soru yok
	playFile   func(ctx context.Context, path string) error
	makeSpeech func(context.Context, app.TTSRequest) (*app.TTSResult, error)

	soundList   []sound  // idSoundList satırları
	pickedNames []string // liste yenilenirken korunacak seçim
	filling     bool     // liste yeniden yazılıyor; seçim bildirimleri sayılmaz
	keep        soundPrefs
	keepErr     error // ayar okunamadı; otomatik silme çalışmıyor
	shownKeep   int   // idSoundKeep'e yazılan kayıtlı değer; -1 henüz yok
	soundAgain  bool  // liste okunurken yeniden istendi

	playing     string // çalan sesin adı
	autoClean   bool   // yalnız gerçek pencerede açılır
	soundsAsked bool   // ilk açılış sorusu yanıtlanmış
	asking      bool
	cleanMsg    string // son bildirilen otomatik silme sorunu; aynısı yinelenmez
}

var soundColumns = []struct {
	key   string
	width int // 96 DPI
}{{"sounds.made", 160}, {"sounds.length", 80}, {"sounds.size", 90}, {"sounds.expires", 180}}

// --- Liste denetimi (SysListView32) ---

type lvColumn struct {
	mask       uint32
	format, cx int32
	text       *uint16
	max, sub   int32
	rest       [5]int32
}

type lvItem struct {
	mask             uint32
	item, sub        int32
	state, stateMask uint32
	text             *uint16
	max, image       int32
	param            uintptr
	indent, group    int32
	columns          uint32
	columnList       uintptr
	columnFormat     uintptr
	groupIndex       int32
}

const lvSelected, lvFocused = 2, 1

func (u *ui) initSounds() {
	h := u.ctl[idSoundList]
	send(h, 0x1036 /* LVM_SETEXTENDEDLISTVIEWSTYLE */, 0x10020, 0x10020) // FULLROWSELECT | DOUBLEBUFFER
	for i := range soundColumns {
		c := lvColumn{mask: 0x2 | 0x4 | 0x8, cx: 50, text: wide(""), sub: int32(i)}
		procSendMessage.Call(h, 0x1061 /* LVM_INSERTCOLUMNW */, uintptr(i), uintptr(unsafe.Pointer(&c)))
	}
}

func (u *ui) sizeSoundColumns() {
	for i, c := range soundColumns {
		send(u.ctl[idSoundList], 0x101E /* LVM_SETCOLUMNWIDTH */, uintptr(i), uintptr(u.px(c.width)))
	}
}

func (u *ui) selectSound(i int, state uint32) {
	it := lvItem{state: state, stateMask: lvSelected | lvFocused}
	procSendMessage.Call(u.ctl[idSoundList], 0x102B /* LVM_SETITEMSTATE */, uintptr(i), uintptr(unsafe.Pointer(&it)))
}

// pickedSounds seçili seslerin adlarıdır.
func (u *ui) pickedSounds() []string {
	var names []string
	for i := -1; ; {
		i = int(int32(send(u.ctl[idSoundList], 0x100C /* LVM_GETNEXTITEM */, uintptr(i), lvSelected)))
		if i < 0 || i >= len(u.soundList) {
			return names
		}
		names = append(names, u.soundList[i].Name)
	}
}

// onSoundList listenin bildirimlerini işler; lp bildirimin adresidir.
func (u *ui) onSoundList(code int32, lp uintptr) {
	switch code {
	case -101: // LVN_ITEMCHANGED
		if !u.filling {
			u.showSounds()
		}
	case -3: // NM_DBLCLK
		u.playSound()
	case -155: // LVN_KEYDOWN
		var vk uint16
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&vk)), lp+24, 2)
		ctrl, _, _ := procGetKeyState.Call(vkCtrl)
		switch {
		case vk == 0x2E: // Delete
			u.deleteSounds(u.pickedSounds())
		case vk == 'A' && ctrl&0x8000 != 0:
			u.selectSound(-1, lvSelected)
		}
	}
}

// --- Gösterim ---

func (u *ui) keepText(hours int) string { return u.t("keep.h" + strconv.Itoa(hours)) }

// decimal ondalık ayırıcıyı arayüz diline uydurur.
func (u *ui) decimal(s string) string {
	if u.prefs.UILanguage == "tr" {
		return strings.ReplaceAll(s, ".", ",")
	}
	return s
}

func (u *ui) sizeText(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", (n+1023)>>10)
	}
	return u.decimal(fmt.Sprintf("%.1f MB", float64(n)/(1<<20)))
}

func lengthText(d time.Duration) string {
	if d <= 0 {
		return "–"
	}
	s := int(d.Round(time.Second).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// fillSounds listeyi seçimi koruyarak yeniden yazar.
func (u *ui) fillSounds() {
	h := u.ctl[idSoundList]
	u.filling = true
	send(h, 0x0B /* WM_SETREDRAW */, 0, 0)
	send(h, 0x1009 /* LVM_DELETEALLITEMS */, 0, 0)
	var total int64
	for i, s := range u.soundList {
		total += s.Size
		until := u.t("sounds.never")
		if u.keepErr == nil && u.keep.Asked && u.keep.KeepHours > 0 && !slices.Contains(u.keep.Excluded, s.Name) {
			until = s.expires(u.keep.KeepHours).Format(u.t("sounds.date"))
		}
		for sub, text := range []string{s.Made.Format(u.t("sounds.date")), lengthText(s.Duration), u.sizeText(s.Size), until} {
			msg := uintptr(0x1074) // LVM_SETITEMTEXTW
			if sub == 0 {
				msg = 0x104D // LVM_INSERTITEMW
			}
			it := lvItem{mask: 1, item: int32(i), sub: int32(sub), text: wide(text)}
			row := uintptr(0)
			if sub > 0 {
				row = uintptr(i)
			}
			procSendMessage.Call(h, msg, row, uintptr(unsafe.Pointer(&it)))
		}
	}
	focused := false
	for i, s := range u.soundList {
		if slices.Contains(u.pickedNames, s.Name) {
			state := uint32(lvSelected)
			if !focused {
				state, focused = lvSelected|lvFocused, true
			}
			u.selectSound(i, state)
		}
	}
	if !focused && len(u.soundList) > 0 {
		u.selectSound(0, lvFocused) // klavyeyle listeye girilebilsin
	}
	send(h, 0x0B, 1, 0)
	procInvalidateRect.Call(h, 0, 1)
	u.filling = false

	info := u.t("sounds.empty")
	if len(u.soundList) > 0 {
		info = u.t("sounds.total", len(u.soundList), u.sizeText(total))
	}
	switch {
	case u.keepErr != nil:
		info += "\n" + u.t("sounds.keep_broken")
	case !u.keep.Asked && len(u.soundList) > 0:
		info += "\n" + u.t("sounds.not_asked")
	}
	setText(u.ctl[idSoundInfo], info)
	u.showSounds()
}

// showSounds düğmeleri seçime ve çalan sese göre açıp kapatır.
func (u *ui) showSounds() {
	n := len(u.pickedSounds())
	on := map[int]bool{
		idSoundPlay: n == 1 && !u.tasks.active("speech"), idSoundStop: u.playing != "",
		idSoundSave: n == 1, idSoundDelete: n > 0, idSoundDeleteAll: len(u.soundList) > 0,
	}
	for id, v := range on {
		if v {
			u.enable(id, true)
		}
	}
	// Basılan düğme kapanacaksa odak eşine veya listeye geçer; klavye kullanıcısı
	// yerini kaybetmez.
	focus, _, _ := procGetFocus.Call()
	for id, v := range on {
		if v {
			continue
		}
		if focus == u.ctl[id] {
			next := idSoundList
			if id == idSoundPlay && on[idSoundStop] {
				next = idSoundStop
			} else if id == idSoundStop && on[idSoundPlay] {
				next = idSoundPlay
			}
			procSetFocus.Call(u.ctl[next])
		}
		u.enable(id, false)
	}
}

// retextSounds sayfanın dile bağlı metinlerini yeniler; kaydedilmemiş süre seçimi korunur.
func (u *ui) retextSounds() {
	for i, c := range soundColumns {
		col := lvColumn{mask: 0x4, text: wide(u.t(c.key))}
		procSendMessage.Call(u.ctl[idSoundList], 0x1060 /* LVM_SETCOLUMNW */, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
	u.fillKeep(u.selected(idSoundKeep))
	u.rememberPicks()
	u.fillSounds()
}

func (u *ui) fillKeep(sel int) {
	var items []string
	for _, h := range keepHours {
		items = append(items, u.keepText(h))
	}
	u.fill(idSoundKeep, items, sel)
}

func (u *ui) rememberPicks() { u.pickedNames = u.pickedSounds() }

// loadSounds listeyi ve otomatik silme ayarını arka planda okur.
func (u *ui) loadSounds() {
	s := u.sounds
	started := u.tasks.start("sounds-list", func(context.Context) func() {
		list, err := s.list(true)
		keep, keepErr := s.prefs()
		return func() {
			if u.soundAgain { // okuma sırasında değişti; eski sonuç gösterilmez
				u.soundAgain = false
				u.loadSounds()
				return
			}
			u.rememberPicks()
			u.soundList, u.keep, u.keepErr = list, keep, keepErr
			switch {
			case keepErr != nil:
				u.shownKeep = -1
				u.fillKeep(-1)
			case u.shownKeep != keep.KeepHours:
				u.shownKeep = keep.KeepHours
				u.fillKeep(slices.Index(keepHours, keep.KeepHours))
			}
			u.fillSounds()
			if err != nil {
				u.fail(err)
			}
		}
	}, u.post)
	if !started {
		u.soundAgain = true
	}
}

// refreshSounds sayfa açıksa listeyi yeniler; kapalıysa açılınca zaten okunur.
func (u *ui) refreshSounds() {
	if u.page == pageSounds {
		u.loadSounds()
	}
}

// --- Düğmeler ---

func (u *ui) soundCommand(id int) {
	switch id {
	case idSoundPlay:
		u.playSound()
	case idSoundStop:
		if u.playing != "" { // süren üretim bu düğmeyle kesilmez
			u.tasks.cancel("speech")
		}
	case idSoundSave:
		if names := u.pickedSounds(); len(names) == 1 {
			u.copySound(names[0], names[0])
		}
	case idSoundDelete:
		u.deleteSounds(u.pickedSounds())
	case idSoundDeleteAll:
		var names []string
		for _, s := range u.soundList {
			names = append(names, s.Name)
		}
		u.deleteSounds(names)
	case idSoundKeepSave:
		u.saveKeep()
	}
}

func (u *ui) playSound() {
	if names := u.pickedSounds(); len(names) == 1 {
		u.playMade(names[0])
	}
}

// playMade output\desktop'taki sesi çalar; ses çalarken silinemez.
func (u *ui) playMade(name string) {
	release := u.sounds.hold(name)
	path := filepath.Join(u.sounds.dir(), name)
	playFile := u.playFile
	started := u.play(func(ctx context.Context) error {
		defer release()
		return playFile(ctx, path)
	})
	if !started {
		release()
		return
	}
	u.playing = name
	u.showSounds()
}

// copySound sesi kullanıcının seçtiği yere kopyalar. Ses, dosya penceresi
// açılmadan korunur: pencere açıkken otomatik silme çalışabilir.
func (u *ui) copySound(name, suggested string) {
	s := u.sounds
	release := s.hold(name)
	path := u.savePath(suggested)
	if path == "" {
		release()
		return
	}
	started := u.run("files", func(context.Context) func() {
		defer release()
		if s.inside(path) {
			return func() { u.status(u.t("sounds.copy_inside")) }
		}
		data, err := os.ReadFile(filepath.Join(s.dir(), name))
		if err == nil {
			err = core.WriteFileAtomic(path, data)
		}
		return func() { u.done(err, "status.saved", path) }
	})
	if !started {
		release()
	}
}

// deleteSounds sesleri kullanıcı onaylarsa siler.
func (u *ui) deleteSounds(names []string) {
	if len(names) == 0 || !u.confirm(u.t("sounds.confirm_delete", len(names))) {
		return
	}
	s := u.sounds
	u.run("sounds", func(ctx context.Context) func() {
		r := s.delete(ctx, names)
		return func() {
			u.forget(r.removed)
			u.status(u.removalText(r))
			u.loadSounds()
		}
	})
}

func (u *ui) removalText(r removal) string {
	lines := []string{u.t("sounds.deleted", len(r.removed))}
	if len(r.busy) > 0 {
		lines = append(lines, u.t("sounds.busy", len(r.busy)))
	}
	if len(r.failed) > 0 {
		lines = append(lines, u.failedText(r))
	}
	return strings.Join(lines, "\n")
}

func (u *ui) failedText(r removal) string {
	return u.t("sounds.failed", len(r.failed), r.failed[0], r.err.Error())
}

// forget silinen ses Seslendir sayfasındaki son sonuçsa onu bırakır.
func (u *ui) forget(names []string) {
	if u.spoken != "" && slices.Contains(names, filepath.Base(u.spoken)) {
		u.spoken = ""
	}
}

// --- Otomatik silme ---

// saveKeep seçili süreyi kaydeder. Yeni süre hemen ses sildirecekse önce sorar ve
// yalnız soruda sayılanları siler; o sırada süresi dolanlar sonraki taramaya kalır.
func (u *ui) saveKeep() {
	i := u.selected(idSoundKeep)
	if i < 0 || i >= len(keepHours) {
		u.status(u.t("sounds.need_keep"))
		return
	}
	hours, s := keepHours[i], u.sounds
	u.run("sounds", func(context.Context) func() {
		p := s.known() // ayrılan sesler kurtarılamazsa yeniden sorulur
		p.KeepHours = hours
		list, err := s.list(false)
		names := s.expired(list, p)
		return func() {
			if err != nil {
				u.fail(err)
				return
			}
			if len(names) > 0 && !u.confirm(u.t("sounds.confirm_keep", u.keepText(hours), len(names))) {
				u.shownKeep = -1 // kayıtlı değere dön
				u.loadSounds()
				return
			}
			u.run("sounds", func(ctx context.Context) func() {
				p, err := s.change(func(p *soundPrefs) { p.KeepHours = hours })
				var r removal
				var cleanErr error
				if err == nil && len(names) > 0 {
					r, cleanErr = s.deleteExpired(ctx, names)
				}
				return func() {
					u.done(err, "sounds.keep_saved", u.keepText(hours))
					u.loadSounds()
					if err == nil {
						u.cleaned(r, cleanErr)
						u.soundsAsked = p.Asked
						u.askSounds(true)
					}
				}
			})
		}
	})
}

// startSounds otomatik silmeyi başlatır; yalnız gerçek pencerede çağrılır.
func (u *ui) startSounds(visible bool) {
	u.autoClean = true
	if r, _, err := procSetTimer.Call(u.hwnd, soundTimer, uintptr(soundPeriod.Milliseconds()), 0); r == 0 {
		u.fail(fmt.Errorf("SetTimer: %w", err)) // açılıştaki silme yine çalışır
	}
	u.askSounds(visible)
	u.cleanSounds()
}

// askSounds bu sürümden önce üretilmiş seslerin otomatik silinip silinmeyeceğini
// bir kez sorar. Pencere görünmüyorsa soru pencere açılana kadar bekler; yanıt
// diske yazılmadan hiçbir ses otomatik silinmez.
func (u *ui) askSounds(visible bool) {
	if !u.autoClean || u.soundsAsked || u.asking || u.quitting {
		return
	}
	s := u.sounds
	u.asking = u.tasks.start("sounds-ask", func(context.Context) func() {
		p, err := s.prefs()
		var list []sound
		if err == nil && !p.Asked {
			list, err = s.list(false)
		}
		if err == nil && !p.Asked && len(list) == 0 { // sorulacak ses yok
			p, err = s.change(func(p *soundPrefs) { p.Asked = true })
		}
		if err == nil && p.Asked {
			s.ensureSpare()
		}
		return func() {
			if err != nil || p.Asked || !visible {
				u.asking = false
				u.soundsAsked = err == nil && p.Asked
				if err != nil {
					u.reportClean(u.errText(err))
				}
				return
			}
			// Soru açıkken bekleyen diğer arayüz işleri (ör. ayarların doldurulması)
			// geride kalmasın diye sıranın sonuna alınır.
			u.post(func() { u.answerSounds(p, list) })
		}
	}, u.post)
}

func (u *ui) answerSounds(p soundPrefs, list []sound) {
	text := u.t("sounds.ask", len(list), u.keepText(p.KeepHours))
	if p.Lost {
		text += "\n\n" + u.t("sounds.ask_lost")
	}
	include := !u.quitting && u.confirm(text)
	if u.quitting { // yanıt sayılmaz; sonraki açılışta yeniden sorulur
		return
	}
	s := u.sounds
	if !u.tasks.start("sounds-ask", func(context.Context) func() {
		_, err := s.change(func(q *soundPrefs) {
			q.KeepHours, q.Asked = p.KeepHours, true
			if !include {
				q.exclude(list)
			}
		})
		return func() {
			u.asking = false
			u.soundsAsked = err == nil
			if err != nil {
				u.fail(err)
				return
			}
			u.refreshSounds()
			u.cleanSounds()
		}
	}, u.post) {
		u.asking = false
	}
}

// cleanSounds süresi dolan sesleri arka planda siler. Kayıt sürerken beklenir:
// iletisi kayıt durumunun üstüne yazılmasın.
func (u *ui) cleanSounds() {
	if !u.autoClean || u.cleanWaits() {
		return
	}
	s := u.sounds
	u.tasks.start("sounds-clean", func(ctx context.Context) func() {
		r, err := s.clean(ctx)
		return func() {
			u.cleaned(r, err)
			if len(r.unsure) > 0 {
				u.post(func() { u.askClock(r.unsure, r.jump) }) // bekleyen işler geride kalmasın
			}
		}
	}, u.post)
}

func (u *ui) cleanWaits() bool {
	return u.quitting || u.dict.current() != idle || u.stopSample != nil
}

// cleaned otomatik silmenin sonucunu gösterir.
func (u *ui) cleaned(r removal, err error) {
	u.forget(r.removed)
	if len(r.removed) > 0 {
		u.refreshSounds()
	}
	switch {
	case err != nil:
		u.reportClean(u.errText(err))
	case len(r.failed) > 0:
		u.reportClean(u.failedText(r))
	default:
		u.cleanMsg = ""
	}
}

// askClock sistem saati sıçradıktan sonra süresi dolmuş görünen sesleri sorar.
// Evet yalnız sorulanları siler ve saati onaylar; Hayır o anki bütün sesleri
// otomatik silme dışında bırakır. Pencere görünmüyorsa veya başka soru açıksa
// sorulmaz, ses de silinmez; pencere açılınca veya sonraki taramada yinelenir.
func (u *ui) askClock(names []string, jump int) {
	if u.asking || u.cleanWaits() || !u.canAsk() {
		return
	}
	if _, ok := u.sounds.clock(); ok { // bu arada yanıtlandı
		return
	}
	u.asking = true
	yes := u.confirm(u.t("sounds.ask_clock", len(names)))
	if u.quitting {
		return
	}
	s := u.sounds
	u.asking = u.tasks.start("sounds-ask", func(ctx context.Context) func() {
		var r removal
		var err error
		if yes {
			r, err = s.deleteExpired(ctx, names)
		} else {
			var list []sound
			if list, err = s.list(false); err == nil {
				_, err = s.change(func(p *soundPrefs) { p.exclude(list) })
			}
		}
		if err == nil {
			s.trust(jump)
		}
		return func() {
			u.asking = false
			u.cleaned(r, err)
			u.refreshSounds()
		}
	}, u.post)
}

// reportClean otomatik silme sorununu bildirir; aynı sorun her denemede yinelenmez.
func (u *ui) reportClean(msg string) {
	msg = u.t("sounds.clean_problem") + "\n" + msg
	if msg != u.cleanMsg {
		u.cleanMsg = msg
		u.notice(msg)
	}
}
