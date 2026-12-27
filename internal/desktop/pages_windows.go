package desktop

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"echoink/internal/app"
	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/lab"
)

// pages Modeller ve Lab sayfalarının, mikrofon ve iş parçacığı seçiminin
// durumudur. İşlevler testte gerçek aygıta ve ağa çıkmamak için değiştirilir.
type pages struct {
	microphones func() ([]audio.Device, error)
	install     func(ctx context.Context, name string, progress func(done, total int64)) error

	found []audio.Device // takılı mikrofonlar
	mics  []audio.Device // idMic satırları; ilki Windows varsayılanı

	catalog   []app.ModelStatus // kurulabilen modeller, idModelList satırları
	modelsErr error
	modelSel  string // listede seçili model
	// installed süren bir denetim başladıktan sonra kurulanlardır; denetimin eski
	// sonucu onları kurulu değil göstermesin.
	installed map[string]bool

	installing          string // indirilen model
	installDone, instOf int64
	lastInstalled       string
	failed              string // son denemesi bitmeyen model

	lab        []lab.Summary
	labNotices []core.Notice // okunamayan kayıtlar
	labErr     error
	labLoaded  bool
}

// openPage sayfayı kullanıcı seçtiğinde gösterir ve değişmiş olabilecek veriyi okur.
func (u *ui) openPage(page int) {
	u.showPage(page)
	switch page {
	case pageSounds:
		u.loadSounds()
	case pageSettings:
		u.loadMics()
	case pageLab:
		u.loadLab()
	}
}

// --- Mikrofon ve iş parçacığı ---

// loadMics takılı mikrofonları listeler, hiçbirini açmaz. Kaydedilmemiş seçim korunur.
func (u *ui) loadMics() {
	list := u.microphones
	u.tasks.start("microphones", func(context.Context) func() {
		found, err := list()
		return func() {
			if err != nil {
				u.fail(err)
				return
			}
			sel := u.settings.Microphone
			if i := u.selected(idMic); i >= 0 && i < len(u.mics) {
				sel = u.mics[i].ID
			}
			u.found = found
			u.fillMics(sel)
		}
	}, u.post)
}

// fillMics sel takılı değilse onu listede öyle gösterir; başka mikrofon seçmez.
func (u *ui) fillMics(sel string) {
	u.mics = append([]audio.Device{{Name: u.t("settings.mic_default")}}, u.found...)
	at := -1
	for i, d := range u.mics {
		if d.ID == sel {
			at = i
			break
		}
	}
	if at < 0 {
		at = len(u.mics)
		u.mics = append(u.mics, audio.Device{ID: sel, Name: u.t("settings.mic_missing")})
	}
	var names []string
	for _, d := range u.mics {
		names = append(names, d.Name)
	}
	u.fill(idMic, names, at)
}

func (u *ui) fillThreads() {
	items := []string{u.t("settings.threads_auto")}
	for i := 1; i <= max(runtime.NumCPU(), u.settings.STTThreads); i++ {
		items = append(items, strconv.Itoa(i))
	}
	u.fill(idThreads, items, u.settings.STTThreads)
}

// --- Modeller ---

func (u *ui) fillCatalog() {
	h := u.ctl[idModelList]
	send(h, 0x184 /* LB_RESETCONTENT */, 0, 0)
	want := u.modelSel
	if want == "" {
		want = u.settings.STTModel
	}
	for i, m := range u.catalog {
		text := m.Name + " – " + u.modelState(m)
		if m.Name == u.settings.STTModel {
			text += " " + u.t("models.selected")
		}
		sendText(h, 0x180 /* LB_ADDSTRING */, 0, text)
		if m.Name == want {
			send(h, 0x186 /* LB_SETCURSEL */, uintptr(i), 0)
		}
	}
	u.showModel()
}

// modelState eksik, bozuk ve başka nedenle doğrulanamayan modeli ayırır.
// Chatterbox'ta boyut yalnız model dosyalarınındır.
func (u *ui) modelState(m app.ModelStatus) string {
	if m.Ready {
		return u.t("models.ready")
	}
	state := u.t("models.unverified")
	switch m.Code {
	case core.CodeModelMissing:
		state = u.t("models.missing")
	case core.CodeModelCorrupt:
		state = u.t("models.corrupt")
	}
	if m.Engine == "chatterbox" {
		state = u.t("models.speech", state)
		if m.DownloadBytes > 0 { // 0 bilinmiyor demektir
			state += " " + u.t("models.speech_size", float64(m.DownloadBytes)/1e9)
		}
	}
	return state
}

// showModel seçili modelin açıklamasını, düğmeleri ve kurulumun durumunu gösterir.
func (u *ui) showModel() {
	info, label, can := u.t("models.loading"), u.t("models.install"), false
	i := u.selected(idModelList)
	switch {
	case i >= 0 && i < len(u.catalog):
		m := u.catalog[i]
		u.modelSel = m.Name
		if m.Ready {
			info = u.t("models.ready_info", m.Name)
			break
		}
		info, can = m.Name+": "+u.modelState(m)+".\n\n"+u.t("models.install_info"), u.installing == ""
		if m.Name == u.failed {
			label = u.t("models.retry")
		}
	case u.modelsErr != nil:
		info = u.t("models.list_failed") + "\n" + u.errText(u.modelsErr)
	case len(u.catalog) > 0:
		info = u.t("need.model")
	}
	// İlerleme sık gelir; değişmeyen metni yeniden yazmak kaydırmayı başa alırdı.
	if getText(u.ctl[idModelInfo]) != info {
		setText(u.ctl[idModelInfo], info)
	}
	if getText(u.ctl[idInstall]) != label {
		setText(u.ctl[idInstall], label)
	}
	u.enable(idInstall, can)
	u.enable(idInstallCancel, u.installing != "")

	const mb = 1e6
	text, done, total := "", float64(u.installDone), float64(u.instOf)
	switch {
	case u.installing != "" && total > 0:
		text = u.t("models.progress", u.installing, done/mb, total/mb, int(100*done/total))
	case u.installing != "":
		text = u.t("models.progress_unknown", u.installing, done/mb)
	case u.failed != "":
		text = u.t("models.failed", u.failed)
	case u.lastInstalled != "":
		text = u.t("models.done", u.lastInstalled)
	}
	setText(u.ctl[idInstallState], text)
}

// setState code boşsa modeli kurulu, değilse o nedenle hazır değil gösterir.
func (u *ui) setState(name, code string) {
	for i := range u.catalog {
		if u.catalog[i].Name == name {
			u.catalog[i].Ready, u.catalog[i].Code = code == "", code
		}
	}
	u.fillCatalog()
}

// installModel seçili modeli internetten indirir. Yalnız "indir ve kur"
// düğmesinden çağrılır; hiçbir hata veya eksik kendiliğinden indirme başlatmaz.
func (u *ui) installModel() {
	i := u.selected(idModelList)
	if i < 0 || i >= len(u.catalog) {
		u.status(u.t("need.model"))
		return
	}
	if u.catalog[i].Ready {
		return
	}
	name, install := u.catalog[i].Name, u.install
	started := u.run("install", func(ctx context.Context) func() {
		err := install(ctx, name, func(done, total int64) {
			u.post(func() {
				u.installDone, u.instOf = done, total
				u.showModel()
			})
		})
		return func() {
			u.installing = ""
			if err != nil {
				u.failed = name
				u.showModel()
				if msg := u.fail(err); core.KindOf(err) != core.KindCanceled {
					u.notice(msg)
				}
				return
			}
			u.lastInstalled = name
			if u.tasks.active("models") {
				if u.installed == nil {
					u.installed = map[string]bool{}
				}
				u.installed[name] = true
			}
			u.setState(name, "")
			u.notice(u.t("models.done", name))
		}
	})
	if started {
		u.installing, u.failed, u.lastInstalled = name, "", ""
		u.installDone, u.instOf = 0, 0
		u.showModel()
		u.status(u.t("models.started", name))
	}
}

// offerModel eksik veya bozuk modelde kurma sayfasını hazırlar; indirmez.
func (u *ui) offerModel(err error) {
	code := core.CodeOf(err)
	if code != core.CodeModelMissing && code != core.CodeModelCorrupt {
		return
	}
	u.modelSel = u.settings.STTModel
	u.setState(u.modelSel, code)
	u.showPage(pageModels)
}

// --- Lab ---

func (u *ui) loadLab() {
	u.tasks.start("lab", func(context.Context) func() {
		list, notices, err := u.app.LabResultsNotices()
		return func() {
			u.lab, u.labNotices, u.labErr, u.labLoaded = list, notices, err, true
			u.showLab()
		}
	}, u.post)
}

func (u *ui) showLab() {
	text := ""
	switch {
	case !u.labLoaded:
	case u.labErr != nil:
		text = u.errText(u.labErr)
	case len(u.lab) == 0:
		text = u.t("lab.empty")
	default:
		var items []string
		for i := len(u.lab) - 1; i >= 0; i-- { // yeniden eskiye
			items = append(items, u.labItem(u.lab[i]))
		}
		text = strings.Join(items, "\n\n")
	}
	if len(u.labNotices) > 0 { // uyarı uzun listenin altında kaybolmasın
		text = strings.TrimSpace(u.withNotices("", u.labNotices) + "\n\n" + text)
	}
	setText(u.ctl[idLab], text)
}

// labItem kayıttaki değerleri olduğu gibi yazar; ölçülmeyen NOT RUN, alınamayan
// N/A kalır.
func (u *ui) labItem(s lab.Summary) string {
	unit := func(m core.Metric, unit string) string {
		if _, ok := m.Value(); ok {
			return m.String() + unit
		}
		return m.String()
	}
	status := s.Status
	if key, ok := map[string]string{
		lab.StatusOK: "lab.ok", lab.StatusFail: "lab.fail", lab.StatusTimeout: "lab.timeout", lab.StatusCanceled: "lab.canceled",
	}[s.Status]; ok {
		status = u.t(key)
	}
	if s.ErrorCode != "" {
		status += " (" + s.ErrorCode + ")"
	}
	head := []string{s.Time.Local().Format("2006-01-02 15:04"), strings.ToUpper(s.Kind)}
	for _, v := range []string{s.Model, s.Quant, s.Device, s.Language} {
		if v != "" {
			head = append(head, v)
		}
	}
	m := s.Metrics
	lines := []string{
		strings.Join(append(head, status), " · "),
		u.t("lab.times", unit(m.AudioMS, " ms"), unit(m.LoadMS, " ms"), unit(m.TotalMS, " ms")),
	}
	var runs []string
	for _, r := range s.Runs {
		phase := r.Phase
		if key, ok := map[string]string{"cold": "lab.cold", "warm": "lab.warm"}[r.Phase]; ok {
			phase = u.t(key)
		}
		runs = append(runs, fmt.Sprintf("%s %s (RTF %s)", phase, unit(r.ElapsedMS, " ms"), r.RTF))
	}
	if len(runs) > 0 {
		lines = append(lines, u.t("lab.runs", strings.Join(runs, ", ")))
	}
	lines = append(lines, u.t("lab.memory", unit(m.PeakRAMMB, " MB"), unit(m.VRAMMB, " MB")))
	if s.Kind == "stt" {
		lines = append(lines, fmt.Sprintf("WER: %s · CER: %s", m.WER, m.CER))
	}
	return strings.Join(lines, "\n   ")
}
