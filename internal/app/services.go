package app

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/lab"
	"echoink/internal/voice"
)

// Uyarı kodları; kelime listesi uyarılarının kodları stt paketindedir.
const (
	NoticeCPUSlow           = "cpu_slow"
	NoticeVoiceNotUpdated   = "voice_setting_not_updated"
	NoticeLabRecordsSkipped = "lab_records_skipped"
)

// ConsentText izin beyanının "tr" veya "en" metnidir; başka dilde boştur. Aynı
// dil NewVoice.ConsentLanguage ile verilir, profille gösterilen metin saklanır.
func ConsentText(lang string) string { return voice.ConsentText(lang) }

// CPUWarningText CPU uyarısının metnidir; "en" dışında Türkçedir.
func CPUWarningText(lang string) string {
	if lang == "en" {
		return "Speech generation on the CPU is very slow: in our measurement, 37 seconds of audio took about 10.5 minutes."
	}
	return CPUWarning
}

// Microphones takılı mikrofonları listeler; mikrofonu açmaz. Mikrofon yoksa
// liste boştur.
func (a *App) Microphones() ([]audio.Device, error) { return a.devices() }

// Record ayarda seçili mikrofondan, seçim yoksa Windows varsayılanından kaydeder.
// Yalnız kullanıcının açık işlemiyle çağrılır. Seçili mikrofon takılı değilse
// başkasına geçmez, KindDevice döner. İmzası audio.Record ile aynıdır.
func (a *App) Record(ctx context.Context, stop <-chan struct{}, maxDur time.Duration) (audio.Clip, error) {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return audio.Clip{}, err
	}
	defer end()
	s, err := a.Settings()
	if err != nil {
		return audio.Clip{}, err
	}
	return a.recordFrom(ctx, s.Microphone, stop, maxDur)
}

// InstallModel listedeki STT modelini internetten indirir ve özeti tutarsa kurar.
// Yalnız kullanıcının açık işlemiyle çağrılır. progress nil olabilir; indirilen
// ve toplam baytı alır, toplam bilinmiyorsa 0'dır; beklemeden dönmelidir.
func (a *App) InstallModel(ctx context.Context, name string, progress func(done, total int64)) error {
	ctx, end, err := a.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	return a.whisper.Install(ctx, name, progress)
}

// LabResults kayıtlı Lab deneylerinin içeriksiz özetleridir, eskiden yeniye.
// Yalnız okur. Bozuk kayıt varsa hata döner; sağlamlar için LabResultsNotices.
func (a *App) LabResults() ([]lab.Summary, error) {
	list, err := lab.Store{Dir: filepath.Join(a.home, "lab")}.All()
	if err != nil {
		return nil, err
	}
	out := []lab.Summary{}
	for _, e := range list {
		out = append(out, e.Summary())
	}
	return out, nil
}

// LabResultsNotices, LabResults gibidir ama bozuk kayıt listeyi engellemez:
// sağlam kayıtlar döner, bozukların sayısı NoticeLabRecordsSkipped ile bildirilir.
func (a *App) LabResultsNotices() ([]lab.Summary, []core.Notice, error) {
	list, corrupt, err := lab.Store{Dir: filepath.Join(a.home, "lab")}.Readable()
	if err != nil {
		return nil, nil, err
	}
	out := []lab.Summary{}
	for _, e := range list {
		out = append(out, e.Summary())
	}
	if corrupt == 0 {
		return out, nil, nil
	}
	return out, []core.Notice{{
		Code:    NoticeLabRecordsSkipped,
		Message: fmt.Sprintf("%d Lab kaydı bozuk veya okunamıyor; listede gösterilmiyor.", corrupt),
	}}, nil
}

func messages(list []core.Notice) []string {
	out := []string{}
	for _, n := range list {
		out = append(out, n.Message)
	}
	return out
}
