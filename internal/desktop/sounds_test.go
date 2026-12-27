package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"echoink/internal/app"
	"echoink/internal/audio"
)

var soundsNow = time.Date(2026, 3, 10, 12, 0, 0, 0, time.Local)

// testSounds saati sabit, geçici bir ses klasörü kurar.
func testSounds(t *testing.T) *sounds {
	t.Helper()
	s := newSounds(t.TempDir())
	s.now = func() time.Time { return soundsNow }
	if err := os.MkdirAll(s.dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	return s
}

// addSound şu andan age kadar önce üretilmiş ses koyar ve adını döndürür.
func addSound(t *testing.T, s *sounds, age time.Duration) string {
	t.Helper()
	at := s.now().Add(-age)
	name := "echoink-" + at.Format("20060102-150405") + ".wav"
	putFile(t, filepath.Join(s.dir(), name), at)
	return name
}

func putFile(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("ses"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func (s *sounds) has(name string) bool { return exists(filepath.Join(s.dir(), name)) }

func setKeep(t *testing.T, s *sounds, p soundPrefs) {
	t.Helper()
	if _, err := s.change(func(old *soundPrefs) { *old = p }); err != nil {
		t.Fatal(err)
	}
}

func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("junction kurulamadı: %v %s", err, out)
	}
}

func TestSoundsDeleteOnlyOwnFiles(t *testing.T) {
	s := testSounds(t)
	old := soundsNow.Add(-1000 * time.Hour)
	own := addSound(t, s, 1000*time.Hour)
	const other = "echoink-20250101-101010.wav"
	kept := []string{
		"kayit.wav", "echoink-20250101-101010.mp3", "echoink-20250101-101010 (2).wav", "Echoink-20250102-101010.wav",
		"echoink-20251301-101010.wav", "echoink-2025010-1010101.wav", filepath.Join("alt", other),
		filepath.Join("..", other), filepath.Join("..", "..", "voices", other),
	}
	for _, name := range kept {
		putFile(t, filepath.Join(s.dir(), name), old)
	}
	const folder, linked = "echoink-20250103-101010.wav", "echoink-20250104-101010.wav"
	putFile(t, filepath.Join(s.dir(), folder, "ic.txt"), old)
	outside := filepath.Join(t.TempDir(), "disarida")
	putFile(t, filepath.Join(outside, other), old)
	junction(t, filepath.Join(s.dir(), linked), outside)
	names := append(slices.Clone(kept), folder, linked)

	const symlink = "echoink-20250105-101010.wav"
	if err := os.Symlink(filepath.Join(outside, other), filepath.Join(s.dir(), symlink)); err != nil {
		t.Log("dosya bağlantısı denenmedi (Windows izni yok):", err)
	} else {
		names = append(names, symlink)
	}

	if list, err := s.list(false); err != nil || len(list) != 1 || list[0].Name != own {
		t.Errorf("liste: %+v, %v", list, err)
	}
	if r := s.delete(context.Background(), names); len(r.removed) != 0 || len(r.failed) != len(names) || r.err == nil {
		t.Errorf("elle silme: %+v", r)
	}
	setKeep(t, s, soundPrefs{KeepHours: 3, Asked: true})
	if r, err := s.clean(context.Background()); err != nil || !slices.Equal(r.removed, []string{own}) {
		t.Errorf("otomatik silme: %+v, %v", r, err)
	}
	for _, name := range names {
		if !s.has(name) {
			t.Errorf("silindi: %s", name)
		}
	}
	if s.has(own) || !exists(filepath.Join(outside, other)) || !s.has(filepath.Join(folder, "ic.txt")) {
		t.Error("yanlış dosya silindi veya süresi dolan kaldı")
	}
}

// Ses klasörü başka yere bağlanmışsa oradaki dosyalara dokunulmaz.
func TestSoundsFolderIsLink(t *testing.T) {
	for _, linked := range []string{"output", filepath.Join("output", "desktop")} {
		s := newSounds(t.TempDir())
		s.now = func() time.Time { return soundsNow }
		outside := t.TempDir()
		victim := filepath.Join(outside, "echoink-20250101-101010.wav")
		if linked == "output" {
			victim = filepath.Join(outside, "desktop", "echoink-20250101-101010.wav")
		}
		putFile(t, victim, soundsNow.Add(-1000*time.Hour))
		if err := os.MkdirAll(filepath.Dir(filepath.Join(s.home, linked)), 0o700); err != nil {
			t.Fatal(err)
		}
		junction(t, filepath.Join(s.home, linked), outside)
		setKeep(t, s, soundPrefs{KeepHours: 3, Asked: true})
		if _, err := s.clean(context.Background()); !errors.Is(err, errSoundsPath) {
			t.Errorf("%s: %v", linked, err)
		}
		if r := s.delete(context.Background(), []string{filepath.Base(victim)}); len(r.failed) != 1 || !exists(victim) {
			t.Errorf("%s: %+v", linked, r)
		}
	}
}

func TestSoundsExpiry(t *testing.T) {
	for _, hours := range []int{3, 12, 24, 72, 168} {
		s := testSounds(t)
		limit := time.Duration(hours) * time.Hour
		over, exact, under := addSound(t, s, limit+time.Second), addSound(t, s, limit), addSound(t, s, limit-time.Second)
		// Adı eski ama dosyası yeni ses (saat değişmiş olabilir) erken silinmez.
		touched := addSound(t, s, 5*limit)
		if err := os.Chtimes(filepath.Join(s.dir(), touched), soundsNow, soundsNow); err != nil {
			t.Fatal(err)
		}
		setKeep(t, s, soundPrefs{KeepHours: hours, Asked: true})
		if _, err := s.clean(context.Background()); err != nil {
			t.Fatal(err)
		}
		if s.has(over) || s.has(exact) || !s.has(under) || !s.has(touched) {
			t.Errorf("%d saat: %v %v %v %v", hours, s.has(over), s.has(exact), s.has(under), s.has(touched))
		}
	}
}

func TestSoundsNotDeletedAutomatically(t *testing.T) {
	for name, p := range map[string]soundPrefs{
		"kapalı":             {KeepHours: 0, Asked: true},
		"soru yanıtlanmadı":  {KeepHours: 3},
		"dışarıda bırakıldı": {KeepHours: 3, Asked: true, Excluded: []string{"echoink-20260101-120000.wav"}},
	} {
		s := testSounds(t)
		putFile(t, filepath.Join(s.dir(), "echoink-20260101-120000.wav"), soundsNow.Add(-1000*time.Hour))
		setKeep(t, s, p)
		if r, err := s.clean(context.Background()); err != nil || len(r.removed) != 0 || !s.has("echoink-20260101-120000.wav") {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	s := testSounds(t) // ayar dosyası hiç yok: 3 gün, ama önce sorulur
	old := addSound(t, s, 1000*time.Hour)
	if p, err := s.prefs(); err != nil || p.KeepHours != 72 || p.Asked {
		t.Errorf("başlangıç: %+v, %v", p, err)
	}
	if _, err := s.clean(context.Background()); err != nil || !s.has(old) {
		t.Error("sorulmadan silindi", err)
	}
}

func TestSoundsBrokenSettingDeletesNothing(t *testing.T) {
	for _, data := range []string{
		"", "{", "null", "[]", `{"asked":true,"excluded":[]}`, `{"keep_hours":3,"excluded":[]}`, `{"keep_hours":3,"asked":true}`,
		`{"keep_hours":5,"asked":true,"excluded":[]}`, `{"keep_hours":-3,"asked":true,"excluded":[]}`,
		`{"keep_hours":"3","asked":true,"excluded":[]}`, `{"keep_hours":3,"asked":true,"excluded":["x"]}`,
		`{"keep_hours":3,"asked":true,"excluded":[]}{}`,
	} {
		s := testSounds(t)
		old := addSound(t, s, 1000*time.Hour)
		putFile(t, s.file(), soundsNow)
		if err := os.WriteFile(s.file(), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.clean(context.Background()); err == nil || !s.has(old) {
			t.Errorf("%q: hata %v, dosya duruyor %v", data, err, s.has(old))
		}
	}
	s := testSounds(t) // okunamayan ayar
	old := addSound(t, s, 1000*time.Hour)
	if err := os.MkdirAll(s.file(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.clean(context.Background()); err == nil || !s.has(old) {
		t.Error("okunamayan ayarla silindi")
	}
}

func TestSoundsInUseAndFailedDelete(t *testing.T) {
	s := testSounds(t)
	setKeep(t, s, soundPrefs{KeepHours: 3, Asked: true})
	held, locked, free := addSound(t, s, 10*time.Hour), addSound(t, s, 20*time.Hour), addSound(t, s, 30*time.Hour)
	first, second := s.hold(held), s.hold(held)
	s.remove = func(path string) error {
		if filepath.Base(path) == locked {
			return os.ErrPermission
		}
		return os.Remove(path)
	}
	r, err := s.clean(context.Background())
	if err != nil || !slices.Equal(r.removed, []string{free}) || !slices.Equal(r.busy, []string{held}) ||
		!slices.Equal(r.failed, []string{locked}) || !errors.Is(r.err, os.ErrPermission) {
		t.Errorf("%+v, %v", r, err)
	}
	first()
	first() // ikinci bırakma sayılmaz
	if r := s.delete(context.Background(), []string{held}); len(r.busy) != 1 {
		t.Errorf("hâlâ kullanılan ses silindi: %+v", r)
	}
	second()
	if r := s.delete(context.Background(), []string{held}); len(r.removed) != 1 || s.has(held) {
		t.Errorf("bırakılan ses silinmedi: %+v", r)
	}
}

// --- Pencere ---

// soundUI gizli pencereyi sabit saatle kurar; asked ilk açılış sorusunun yanıtlandığıdır.
func soundUI(t *testing.T, asked bool) *ui {
	t.Helper()
	u, _ := hiddenUI(t, fakeSTT{})
	u.sounds.now = func() time.Time { return soundsNow }
	if err := os.MkdirAll(u.sounds.dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if asked {
		setKeep(t, u.sounds, soundPrefs{KeepHours: 72, Asked: true})
	}
	return u
}

// settleAll birbirini başlatan işlerin de bitmesini bekler.
func settleAll(u *ui) {
	for range 6 {
		settle(u)
	}
}

// answer onay sorularını yanıtlar ve metinlerini toplar.
func answer(u *ui, yes bool) *[]string {
	var asked []string
	u.confirm = func(text string) bool { asked = append(asked, text); return yes }
	return &asked
}

func TestSoundsFirstLaunchQuestion(t *testing.T) {
	for _, yes := range []bool{true, false} {
		u := soundUI(t, false)
		expired, recent := addSound(t, u.sounds, 100*time.Hour), addSound(t, u.sounds, time.Hour)
		asked := answer(u, yes)
		u.startSounds(false) // yalnız tepside: soru bekler
		settleAll(u)
		if len(*asked) != 0 || !u.sounds.has(expired) {
			t.Fatal("pencere görünmeden soruldu veya silindi")
		}
		u.askSounds(true)
		settleAll(u)
		if len(*asked) != 1 || !strings.Contains((*asked)[0], "2 ") {
			t.Fatalf("soru: %q", *asked)
		}
		if u.sounds.has(expired) == yes || !u.sounds.has(recent) {
			t.Errorf("evet=%v: süresi dolan duruyor %v, yeni duruyor %v", yes, u.sounds.has(expired), u.sounds.has(recent))
		}
		u.askSounds(true)
		settleAll(u)
		if len(*asked) != 1 {
			t.Error("ikinci kez soruldu")
		}
		// Hayır denen eski ses sonra da otomatik silinmez, yeni üretilen silinir.
		made := addSound(t, u.sounds, 80*time.Hour)
		u.sounds.now = func() time.Time { return soundsNow.Add(1000 * time.Hour) }
		u.cleanSounds()
		settleAll(u)
		if u.sounds.has(made) || u.sounds.has(recent) == yes {
			t.Errorf("evet=%v: sonraki silme yanlış", yes)
		}
		if !yes {
			if r := u.sounds.delete(context.Background(), []string{recent}); len(r.removed) != 1 {
				t.Error("ayrılan ses elle silinemedi")
			}
		}
	}
}

func TestSoundsQuestionNotNeededOrInterrupted(t *testing.T) {
	u := soundUI(t, false) // eski ses yok: sorulmaz (hiddenUI soruyu hata sayar)
	u.startSounds(true)
	settleAll(u)
	if p, err := u.sounds.prefs(); err != nil || !p.Asked || p.KeepHours != 72 {
		t.Errorf("%+v, %v", p, err)
	}

	u = soundUI(t, false) // soru açıkken uygulama kapanır: yanıt sayılmaz
	old := addSound(t, u.sounds, 100*time.Hour)
	u.confirm = func(string) bool { u.quitting = true; return true }
	u.startSounds(true)
	settleAll(u)
	if p, err := u.sounds.prefs(); err != nil || p.Asked || !u.sounds.has(old) {
		t.Errorf("kapanışta yanıt sayıldı: %+v, %v", p, err)
	}
}

func openSounds(u *ui) {
	u.openPage(pageSounds)
	settleAll(u)
}

func TestSoundsPageListAndDelete(t *testing.T) {
	u := soundUI(t, true)
	openSounds(u)
	if got := getText(u.ctl[idSoundInfo]); got != u.t("sounds.empty") {
		t.Errorf("boş liste: %q", got)
	}
	var names []string
	for _, age := range []time.Duration{time.Hour, 2 * time.Hour, 3 * time.Hour, 4 * time.Hour} {
		names = append(names, addSound(t, u.sounds, age))
	}
	openSounds(u)
	if len(u.soundList) != 4 || u.soundList[0].Name != names[0] || u.soundList[3].Name != names[3] {
		t.Fatalf("en yeni üstte değil: %+v", u.soundList)
	}
	if got := getText(u.ctl[idSoundInfo]); !strings.Contains(got, "4 ") || !strings.Contains(got, "1 KB") {
		t.Errorf("toplam: %q", got)
	}

	asked := answer(u, false)
	u.selectSound(1, lvSelected)
	u.selectSound(2, lvSelected)
	u.command(idSoundDelete, 0)
	settleAll(u)
	if len(*asked) != 1 || !strings.Contains((*asked)[0], "2 ") || !u.sounds.has(names[1]) {
		t.Errorf("onaysız silindi veya adet yanlış: %q", *asked)
	}
	asked = answer(u, true)
	u.command(idSoundDelete, 0)
	settleAll(u)
	if u.sounds.has(names[1]) || u.sounds.has(names[2]) || !u.sounds.has(names[0]) || !u.sounds.has(names[3]) {
		t.Error("seçilenler yerine başka sesler silindi")
	}
	u.command(idSoundDeleteAll, 0)
	settleAll(u)
	if len(*asked) != 2 || !strings.Contains((*asked)[1], "2 ") || len(u.soundList) != 0 || u.sounds.has(names[0]) {
		t.Errorf("tümünü silme: %q, kalan %d", *asked, len(u.soundList))
	}
}

func TestPlayingSoundIsProtected(t *testing.T) {
	u := soundUI(t, true)
	name := addSound(t, u.sounds, 100*time.Hour)
	started := make(chan string, 1)
	u.playFile = func(ctx context.Context, path string) error {
		started <- path
		<-ctx.Done()
		return ctx.Err()
	}
	openSounds(u)
	u.selectSound(0, lvSelected)
	u.command(idSoundPlay, 0)
	if path := <-started; path != filepath.Join(u.sounds.dir(), name) {
		t.Errorf("çalınan: %s", path)
	}
	if r, err := u.sounds.clean(context.Background()); err != nil || len(r.busy) != 1 || !u.sounds.has(name) {
		t.Errorf("çalan ses: %+v, %v", r, err)
	}
	u.command(idSoundStop, 0)
	settleAll(u)
	if r, err := u.sounds.clean(context.Background()); err != nil || len(r.removed) != 1 {
		t.Errorf("durdurulan ses hâlâ tutuluyor: %+v, %v", r, err)
	}
}

func TestSaveKeepAsksBeforeDeleting(t *testing.T) {
	for _, yes := range []bool{false, true} {
		u := soundUI(t, true)
		u.autoClean = true
		name := addSound(t, u.sounds, 10*time.Hour)
		openSounds(u)
		if got := u.selected(idSoundKeep); got != 4 { // 3 gün
			t.Fatalf("seçili süre: %d", got)
		}
		asked := answer(u, yes)
		u.fillKeep(1) // 3 saat; seçmek tek başına kaydetmez
		u.command(idSoundKeep, 1)
		settleAll(u)
		if p, _ := u.sounds.prefs(); p.KeepHours != 72 {
			t.Error("seçim düğmesiz kaydedildi")
		}
		u.command(idSoundKeepSave, 0)
		settleAll(u)
		p, err := u.sounds.prefs()
		if err != nil || len(*asked) != 1 || (p.KeepHours == 3) != yes || u.sounds.has(name) == yes {
			t.Errorf("evet=%v: %+v, %v, soru %q", yes, p, err, *asked)
		}
		if want := map[bool]int{true: 1, false: 4}[yes]; u.selected(idSoundKeep) != want {
			t.Errorf("evet=%v: gösterilen süre %d", yes, u.selected(idSoundKeep))
		}
	}
}

func TestSoundsProblemsAreShown(t *testing.T) {
	u := soundUI(t, true)
	name := addSound(t, u.sounds, 100*time.Hour)
	u.sounds.remove = func(string) error { return os.ErrPermission }
	u.startSounds(true)
	settleAll(u)
	if got := getText(u.ctl[idStatus]); !strings.Contains(got, name) || !u.sounds.has(name) {
		t.Errorf("silinemeyen dosya bildirilmedi: %q", got)
	}
	if err := os.WriteFile(u.sounds.file(), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	openSounds(u)
	if got := getText(u.ctl[idSoundInfo]); !strings.Contains(got, u.t("sounds.keep_broken")) {
		t.Errorf("bozuk ayar sayfada yazmıyor: %q", got)
	}
}

func TestSoundBeingMadeIsNotDeleted(t *testing.T) {
	u := soundUI(t, true)
	u.settings.TTSDevice = "cuda" // CPU onayı sorulmasın
	made, finish := make(chan string, 1), make(chan struct{})
	u.makeSpeech = func(_ context.Context, r app.TTSRequest) (*app.TTSResult, error) {
		if err := os.WriteFile(r.Output, []byte("ses"), 0o600); err != nil {
			return nil, err
		}
		made <- r.Output
		<-finish
		return &app.TTSResult{Output: r.Output}, nil
	}
	setText(u.ctl[idText], "Merhaba")
	u.speak()
	path := <-made
	if r := u.sounds.delete(context.Background(), []string{filepath.Base(path)}); len(r.busy) != 1 || !exists(path) {
		t.Errorf("üretilen ses silindi: %+v", r)
	}
	close(finish)
	settleAll(u)
	if r := u.sounds.delete(context.Background(), []string{filepath.Base(path)}); len(r.removed) != 1 || exists(path) {
		t.Errorf("üretim bitince silinemedi: %+v", r)
	}
}

// Seslendirme kurulu değilken Seslendir sekmesi dosya yolu yerine ne yapılacağını
// söyler; veri klasörü boş olduğu için hata gerçek adaptörden gelir.
func TestSpeakWithoutSpeechEngine(t *testing.T) {
	u := soundUI(t, true)
	u.settings.TTSDevice = "cuda" // CPU onayı sorulmasın
	setText(u.ctl[idText], "Merhaba")
	u.speak()
	settleAll(u)
	if got := getText(u.ctl[idStatus]); got != u.t("speak.not_installed") {
		t.Errorf("durum: %q", got)
	}
}

func TestCopySound(t *testing.T) {
	u := soundUI(t, true)
	name := addSound(t, u.sounds, time.Hour)
	inside, outside := filepath.Join(u.sounds.dir(), "kopya.wav"), filepath.Join(t.TempDir(), name)
	path := inside
	u.savePath = func(string) string { return path }
	u.copySound(name, name)
	settleAll(u)
	if exists(inside) || getText(u.ctl[idStatus]) != u.t("sounds.copy_inside") {
		t.Error("ses klasörünün içine kopyalandı")
	}
	path = outside
	u.copySound(name, name)
	settleAll(u)
	u.sounds.now = func() time.Time { return soundsNow.Add(1000 * time.Hour) }
	if r, err := u.sounds.clean(context.Background()); err != nil || len(r.removed) != 1 {
		t.Errorf("%+v, %v", r, err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "ses" {
		t.Errorf("kopya korunmadı: %q, %v", data, err)
	}
}

// Dosya penceresi açıkken otomatik silme çalışır; kaydedilecek ses silinmez ve
// pencere nasıl kapanırsa kapansın koruma kalkar.
func TestSoundIsProtectedWhileSaveDialogIsOpen(t *testing.T) {
	for _, page := range []string{"sesler", "seslendir"} {
		for _, end := range []string{"kaydet", "vazgeç", "yazılamaz", "meşgul"} {
			u := soundUI(t, true)
			u.autoClean = true
			name := addSound(t, u.sounds, 100*time.Hour)
			target := filepath.Join(t.TempDir(), "kopya.wav")
			finish := make(chan struct{})
			dialogs := 0
			u.savePath = func(string) string {
				dialogs++
				u.cleanSounds()
				settleAll(u)
				if !u.sounds.has(name) {
					t.Errorf("%s/%s: pencere açıkken silindi", page, end)
				}
				switch end {
				case "vazgeç":
					return ""
				case "yazılamaz":
					return filepath.Join(filepath.Dir(target), "yok", "kopya.wav")
				case "meşgul":
					u.tasks.start("files", func(context.Context) func() { <-finish; return func() {} }, u.post)
				}
				return target
			}
			if page == "sesler" {
				openSounds(u)
				u.selectSound(0, lvSelected)
				u.command(idSoundSave, 0)
			} else {
				u.spoken = filepath.Join(u.sounds.dir(), name)
				u.command(idSaveAudio, 0)
			}
			close(finish)
			settleAll(u)
			if dialogs != 1 || exists(target) != (end == "kaydet") {
				t.Errorf("%s/%s: pencere %d kez açıldı, kopya var %v", page, end, dialogs, exists(target))
			}
			if r, err := u.sounds.clean(context.Background()); err != nil || len(r.removed) != 1 {
				t.Errorf("%s/%s: koruma kalkmadı: %+v, %v", page, end, r, err)
			}
		}
	}
}

// Onay sorusu açıkken süresi dolan ses soruda sayılmadı; onayla silinmez.
func TestSaveKeepDeletesOnlyCountedSounds(t *testing.T) {
	u := soundUI(t, true)
	u.autoClean = true
	counted, later := addSound(t, u.sounds, 10*time.Hour), addSound(t, u.sounds, 2*time.Hour)
	openSounds(u)
	var asked []string
	u.confirm = func(text string) bool {
		asked = append(asked, text)
		u.sounds.now = func() time.Time { return soundsNow.Add(2 * time.Hour) }
		return true
	}
	u.fillKeep(1) // 3 saat
	u.command(idSoundKeepSave, 0)
	settleAll(u)
	if len(asked) != 1 || !strings.Contains(asked[0], "1 ") || u.sounds.has(counted) || !u.sounds.has(later) {
		t.Errorf("soru %q, sayılan duruyor %v, sonradan dolan duruyor %v", asked, u.sounds.has(counted), u.sounds.has(later))
	}
	u.cleanSounds()
	settleAll(u)
	if u.sounds.has(later) {
		t.Error("sonraki tarama silmedi")
	}
}

func breakSetting(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Ayar bozulunca veya kaybolunca "Hayır" ile ayrılan sesler unutulmaz.
func TestExcludedSoundsSurviveBrokenSetting(t *testing.T) {
	for _, damage := range []string{"bozuk", "kayıp"} {
		u := soundUI(t, false)
		u.autoClean = true
		kept, other := addSound(t, u.sounds, 100*time.Hour), addSound(t, u.sounds, 50*time.Hour)
		// Önceki sürümün yazdığı ayar: kopyası yok, açılışta oluşur.
		if err := os.MkdirAll(filepath.Dir(u.sounds.file()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(u.sounds.file(), []byte(`{"keep_hours":72,"asked":true,"excluded":["`+kept+`"]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		u.startSounds(true)
		settleAll(u)
		if damage == "bozuk" {
			breakSetting(t, u.sounds.file())
		} else if err := os.Remove(u.sounds.file()); err != nil {
			t.Fatal(err)
		}
		if _, err := u.sounds.clean(context.Background()); err == nil {
			t.Errorf("%s: ayar okunamazken otomatik silme çalıştı", damage)
		}
		openSounds(u)
		asked := answer(u, true)
		u.fillKeep(1) // 3 saat
		u.command(idSoundKeepSave, 0)
		settleAll(u)
		if len(*asked) != 1 || !strings.Contains((*asked)[0], "1 ") || u.sounds.has(other) || !u.sounds.has(kept) {
			t.Errorf("%s: soru %q, ayrılan duruyor %v, diğeri duruyor %v", damage, *asked, u.sounds.has(kept), u.sounds.has(other))
		}
		if p, err := u.sounds.prefs(); err != nil || p.KeepHours != 3 || !slices.Equal(p.Excluded, []string{kept}) {
			t.Errorf("%s: %+v, %v", damage, p, err)
		}
	}
}

// Kopya da okunamıyorsa liste kurtarılamaz; soru bunu açıkça söyler.
func TestLostExclusionsAreStated(t *testing.T) {
	u := soundUI(t, true)
	u.autoClean, u.soundsAsked = true, true
	old := addSound(t, u.sounds, 100*time.Hour)
	breakSetting(t, u.sounds.file())
	breakSetting(t, u.sounds.spare())
	openSounds(u)
	asked := answer(u, false)
	u.fillKeep(1)
	u.command(idSoundKeepSave, 0)
	settleAll(u)
	if len(*asked) != 1 || !strings.Contains((*asked)[0], u.t("sounds.ask_lost")) || !u.sounds.has(old) {
		t.Errorf("soru %q, ses duruyor %v", *asked, u.sounds.has(old))
	}

	u = soundUI(t, false) // olağan ilk soruda bu uyarı yok
	addSound(t, u.sounds, time.Hour)
	asked = answer(u, false)
	u.startSounds(true)
	settleAll(u)
	if len(*asked) != 1 || strings.Contains((*asked)[0], u.t("sounds.ask_lost")) {
		t.Errorf("ilk soru: %q", *asked)
	}
}

// Ayarın kopyası yazılamıyorsa asıl dosya değişmez.
func TestSettingIsNotSavedWithoutSpare(t *testing.T) {
	s := testSounds(t)
	setKeep(t, s, soundPrefs{KeepHours: 72, Asked: true})
	if err := os.Remove(s.spare()); err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(s.spare(), "engel"), soundsNow)
	if _, err := s.change(func(p *soundPrefs) { p.KeepHours = 3 }); err == nil {
		t.Error("hata bildirilmedi")
	}
	if p, err := s.prefs(); err != nil || p.KeepHours != 72 {
		t.Errorf("%+v, %v", p, err)
	}
}

// jumpClock saati ileri veya geri alır; gerçekte hiç süre geçmemiştir.
func jumpClock(s *sounds, by time.Duration) {
	now := s.now()
	s.now = func() time.Time { return now.Add(by) }
	s.passed = func(time.Time, time.Time) time.Duration { return 0 }
}

func TestClockJumpAsksBeforeDeleting(t *testing.T) {
	for _, yes := range []bool{true, false} {
		u := soundUI(t, true)
		u.autoClean = true
		a, b := addSound(t, u.sounds, time.Hour), addSound(t, u.sounds, 2*time.Hour)
		asked := answer(u, yes)
		shown := false
		u.canAsk = func() bool { return shown }
		u.cleanSounds()
		settleAll(u)
		jumpClock(u.sounds, 1000*time.Hour)
		for range 2 { // sıçrama yanıtlanana kadar unutulmaz
			u.cleanSounds()
			settleAll(u)
		}
		if len(*asked) != 0 || !u.sounds.has(a) || !u.sounds.has(b) {
			t.Fatalf("pencere görünmeden soruldu veya silindi: %q", *asked)
		}
		shown = true
		u.open()
		settleAll(u)
		if len(*asked) != 1 || !strings.Contains((*asked)[0], "2 ") || u.sounds.has(a) == yes || u.sounds.has(b) == yes {
			t.Errorf("evet=%v: soru %q, sesler duruyor %v %v", yes, *asked, u.sounds.has(a), u.sounds.has(b))
		}
		// Yanıttan sonra yeniden sorulmaz; otomatik silme diğer seslerde sürer.
		other := addSound(t, u.sounds, 100*time.Hour)
		u.cleanSounds()
		settleAll(u)
		if len(*asked) != 1 || u.sounds.has(other) || u.sounds.has(a) == yes {
			t.Errorf("evet=%v: yanıttan sonra: soru %q, yeni ses duruyor %v", yes, *asked, u.sounds.has(other))
		}
	}
}

func TestClockJumpAnswerAtExitIsIgnored(t *testing.T) {
	u := soundUI(t, true)
	u.autoClean = true
	name := addSound(t, u.sounds, time.Hour)
	u.canAsk = func() bool { return true }
	u.confirm = func(string) bool { u.quitting = true; return true }
	jumpClock(u.sounds, 1000*time.Hour)
	u.cleanSounds()
	settleAll(u)
	if _, ok := u.sounds.clock(); ok || !u.sounds.has(name) {
		t.Error("kapanışta verilen yanıt sayıldı")
	}
}

// Saat, sınırın altında kayarsa veya gerçekten uzun süre geçerse (ör. uyku)
// silme olağan sürer; geri sıçrama ve üretim sırasındaki sıçrama da yakalanır.
func TestClockJumpDetection(t *testing.T) {
	for name, c := range map[string]struct {
		wall, passed time.Duration
		ok           bool
	}{
		"uyku":           {1000 * time.Hour, 1000 * time.Hour, true},
		"küçük düzeltme": {time.Hour + time.Minute, time.Hour, true},
		"ileri":          {1000 * time.Hour, 10 * time.Minute, false},
		"geri":           {-1000 * time.Hour, 10 * time.Minute, false},
	} {
		s := testSounds(t)
		s.clock()
		s.now = func() time.Time { return soundsNow.Add(c.wall) }
		s.passed = func(from, to time.Time) time.Duration {
			if from.Equal(to) {
				return 0
			}
			return c.passed
		}
		s.hold("x")()
		if _, ok := s.clock(); ok != c.ok {
			t.Errorf("%s: %v", name, ok)
		}
	}
	s := newSounds(t.TempDir()) // gerçek saat
	if _, ok := s.clock(); !ok {
		t.Error("gerçek saatte sıçrama görüldü")
	}
}

func TestLeftoverPartialsAreDeleted(t *testing.T) {
	s := testSounds(t)
	partial := func(age time.Duration) string {
		at := soundsNow.Add(-age)
		name := soundName(at) + ".partial"
		putFile(t, filepath.Join(s.dir(), name), at)
		return name
	}
	old, exact, young, held := partial(100*time.Hour), partial(24*time.Hour), partial(23*time.Hour), partial(200*time.Hour)
	fresh := partial(300 * time.Hour) // adı eski, hâlâ yazılıyor
	if err := os.Chtimes(filepath.Join(s.dir(), fresh), soundsNow, soundsNow); err != nil {
		t.Fatal(err)
	}
	const stamp = "echoink-20250101-101010.wav"
	kept := []string{
		young, held, fresh, "kayit.wav.partial", stamp + ".partial.partial", stamp + ".part", "echoink-20250101-101010.partial",
		filepath.Join("alt", stamp+".partial"), filepath.Join("..", stamp+".partial"),
	}
	for _, name := range kept[3:] {
		putFile(t, filepath.Join(s.dir(), name), soundsNow.Add(-1000*time.Hour))
	}
	const folder, linked = "echoink-20250103-101010.wav.partial", "echoink-20250104-101010.wav.partial"
	putFile(t, filepath.Join(s.dir(), folder, "ic.txt"), soundsNow.Add(-1000*time.Hour))
	junction(t, filepath.Join(s.dir(), linked), t.TempDir())
	kept = append(kept, folder, linked)
	defer s.hold(strings.TrimSuffix(held, ".partial"))()

	if list, err := s.list(false); err != nil || len(list) != 0 {
		t.Errorf("yarım dosya listede: %+v, %v", list, err)
	}
	for name, p := range map[string]soundPrefs{"soru yanıtlanmadı": {KeepHours: 72}, "kapalı": {Asked: true}} {
		setKeep(t, s, p)
		if r, err := s.clean(context.Background()); err != nil || len(r.removed) != 0 {
			t.Errorf("%s: %+v, %v", name, r, err)
		}
	}
	setKeep(t, s, soundPrefs{KeepHours: 72, Asked: true})
	r, err := s.clean(context.Background())
	if err != nil || len(r.removed) != 2 || s.has(old) || s.has(exact) || !slices.Equal(r.busy, []string{held}) || len(r.failed) != 0 {
		t.Errorf("%+v, %v", r, err)
	}
	for _, name := range kept {
		if !s.has(name) {
			t.Errorf("silindi: %s", name)
		}
	}

	last := partial(100 * time.Hour)
	jumpClock(s, time.Hour)
	if r, err := s.clean(context.Background()); err != nil || len(r.removed) != 0 || !s.has(last) {
		t.Errorf("saat sıçramışken silindi: %+v, %v", r, err)
	}
}

func TestSoundLengthIsListed(t *testing.T) {
	s := testSounds(t)
	name := addSound(t, s, time.Hour)
	if err := os.WriteFile(filepath.Join(s.dir(), name), audio.EncodeWAV(loud(2)), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := addSound(t, s, 2*time.Hour)
	list, err := s.list(true)
	if err != nil || len(list) != 2 || list[0].Duration != 2*time.Second || list[1].Name != broken || list[1].Duration != 0 {
		t.Errorf("%+v, %v", list, err)
	}
	for d, want := range map[time.Duration]string{0: "–", 65 * time.Second: "1:05", 3725 * time.Second: "1:02:05"} {
		if got := lengthText(d); got != want {
			t.Errorf("%v: %q", d, got)
		}
	}
}
