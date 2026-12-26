package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/lab"
)

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &app{in: strings.NewReader(""), out: &out, err: &errOut}
	code = a.main(context.Background(), args)
	return code, out.String(), errOut.String()
}

func emptyHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "Veri Klasörü ğ")
	t.Setenv(core.HomeEnv, home)
	return home
}

func TestHelpAndUsageErrors(t *testing.T) {
	emptyHome(t)
	code, out, errOut := run(t, "--help")
	if code != 0 || errOut != "" || !strings.Contains(out, "lab export") {
		t.Errorf("yardım: %d %q %q", code, out, errOut)
	}
	if code, out, _ := run(t, "lab", "stt", "--help"); code != 0 || !strings.Contains(out, "-reference") {
		t.Errorf("alt komut yardımı: %d %q", code, out)
	}
	for _, args := range [][]string{
		{}, {"yok"}, {"lab"}, {"stt"}, {"tts"}, {"voice"}, {"engines"}, {"models", "sil"}, {"settings"}, {"settings", "set"},
		{"tts", "--text", "a", "--input", "b.txt", "--output", "c.wav"},
		{"tts", "--text", "merhaba"},
		{"tts", "--text", "merhaba", "--lang", "auto", "--output", "c.wav"},
		{"tts", "--text", "merhaba", "--device", "gpu", "--output", "c.wav"},
		{"tts", "--text", "merhaba", "--output", "c.mp3"},
		{"stt", "--file", "a.wav", "--lang", "de"},
		{"voice", "add", "--name", "Ses", "--sample", "a.wav"}, // izin beyanı yok
		{"voice", "add", "--name", `..\dışarı`, "--sample", "a.wav", "--consent"},
		{"settings", "set", "--stt-model", "yok"}, {"settings", "set", "--lang", "de"}, {"doctor", "fazla"}, {"lab", "stt"},
		{"lab", "stt", "--file", "a.wav", "--record"},
		{"lab", "stt", "--file", "a.wav", "--lang", "de"},
		{"lab", "stt", "--file", "a.wav", "--threads", "0"},
		{"lab", "stt", "--file", "a.wav", "--models", "tiny.en"},
		{"lab", "stt", "--bilinmeyen"},
		{"lab", "export", "--format", "xml"},
	} {
		if code, out, errOut := run(t, args...); code != 2 || out != "" || errOut == "" {
			t.Errorf("%v: kod=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}

func TestJSONErrorsAreSingleObjectOnStdout(t *testing.T) {
	emptyHome(t)
	code, out, errOut := run(t, "lab", "stt", "--json", "--lang", "de", "--file", "x.wav")
	var v struct {
		Error lab.ErrorInfo `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil || v.Error.Kind != core.KindUsage || v.Error.Message == "" {
		t.Errorf("stdout = %q, err = %v", out, err)
	}
	if code != 2 || errOut == "" {
		t.Errorf("kod=%d stderr=%q", code, errOut)
	}
}

func TestDoctorReportsMissingEngine(t *testing.T) {
	home := emptyHome(t)
	code, out, _ := run(t, "doctor", "--json")
	var v struct {
		Home     string `json:"home"`
		STTReady *bool  `json:"stt_ready"`
		Engines  []component
		System   struct {
			Windows string `json:"windows"`
		} `json:"system"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if code != 3 || v.STTReady == nil || *v.STTReady || v.Home != home || v.System.Windows == "" {
		t.Errorf("kod=%d rapor=%+v", code, v)
	}
	if len(v.Engines) != 2 || v.Engines[0].Status != "not_ready" || v.Engines[0].Detail == "" {
		t.Errorf("motorlar = %+v", v.Engines)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Error("doctor klasör oluşturdu")
	}
	code, out, _ = run(t, "doctor")
	if code != 3 || !strings.Contains(out, "whisper.cpp") {
		t.Errorf("metin çıktısı: %d %q", code, out)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	home := emptyHome(t)
	if code, out, errOut := run(t, "settings", "set", "--stt-model", "tiny", "--tts-device", "cpu"); code != 0 {
		t.Fatalf("kod=%d %s%s", code, out, errOut)
	}
	_, out, _ := run(t, "settings", "show", "--json")
	var v struct {
		Settings map[string]string `json:"settings"`
		Words    string            `json:"words_file"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v.Settings["stt_model"] != "tiny" || v.Settings["tts_device"] != "cpu" || v.Settings["language"] != "tr" || !strings.HasPrefix(v.Words, home) {
		t.Errorf("ayarlar = %+v", v)
	}
}

func TestBrokenSettingsWarnAndReset(t *testing.T) {
	home := emptyHome(t)
	sample := filepath.Join(t.TempDir(), "yapay ton.wav")
	tone := make([]float32, 6*audio.SampleRate)
	for i := range tone {
		tone[i] = float32(i%100)/100 - 0.5
	}
	if err := os.WriteFile(sample, audio.EncodeWAV(audio.Clip{Samples: tone}), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := run(t, "voice", "add", "--name", "Ses", "--sample", sample, "--consent"); code != 0 {
		t.Fatalf("ekleme: %d %s", code, errOut)
	}
	file := filepath.Join(home, "config", "settings.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("{bozuk"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, "voice", "remove", "--name", "Ses", "--json")
	var removed struct {
		Removed  string   `json:"removed"`
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out), &removed); err != nil || code != 0 || removed.Removed != "Ses" || len(removed.Warnings) != 1 || errOut == "" {
		t.Errorf("silme: kod=%d %q %q %v", code, out, errOut, err)
	}
	if code, _, errOut := run(t, "settings", "set", "--lang", "fr"); code != 4 || !strings.Contains(errOut, "settings reset") {
		t.Errorf("settings set: %d %q", code, errOut)
	}
	if b, _ := os.ReadFile(file); string(b) != "{bozuk" {
		t.Errorf("bozuk dosya ezildi: %q", b)
	}
	code, out, _ = run(t, "settings", "reset", "--json")
	var reset struct {
		Settings map[string]string `json:"settings"`
		Backup   string            `json:"backup"`
	}
	if err := json.Unmarshal([]byte(out), &reset); err != nil || code != 0 || reset.Settings["language"] != "tr" {
		t.Errorf("settings reset: %d %q %v", code, out, err)
	}
	if b, _ := os.ReadFile(reset.Backup); string(b) != "{bozuk" {
		t.Errorf("yedek = %q", b)
	}
	if code, _, errOut := run(t, "settings", "set", "--lang", "fr"); code != 0 {
		t.Errorf("sıfırlama sonrası set: %d %q", code, errOut)
	}
}

func TestCommandsWithoutEngines(t *testing.T) {
	home := emptyHome(t)
	for _, c := range []struct {
		code int
		args []string
	}{
		{3, []string{"stt", "--file", "a.wav"}},
		{3, []string{"tts", "--text", "merhaba", "--output", filepath.Join(t.TempDir(), "a.wav")}},
		{4, []string{"tts", "--input", "-", "--output", "a.wav"}}, // stdin boş
		{4, []string{"tts", "--text", "merhaba", "--voice", "yok", "--output", "a.wav"}},
		{4, []string{"voice", "remove", "--name", "yok"}},
		{0, []string{"voice", "list", "--json"}},
		{0, []string{"engines", "list", "--json"}},
		{0, []string{"models", "list", "--json"}},
	} {
		if code, out, errOut := run(t, c.args...); code != c.code {
			t.Errorf("%v: kod=%d, beklenen %d; %q %q", c.args, code, c.code, out, errOut)
		}
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Error("okuma komutları klasör oluşturdu")
	}
}

func TestLabSTTWithoutModels(t *testing.T) {
	emptyHome(t)
	if code, out, _ := run(t, "lab", "stt", "--file", "yok.wav"); code != 3 || out != "" {
		t.Errorf("kod=%d stdout=%q", code, out)
	}
}

func TestLabExport(t *testing.T) {
	home := emptyHome(t)
	if err := (lab.Store{Dir: filepath.Join(home, "lab")}).Save(lab.Experiment{ID: "id1", Status: core.NotRun}); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, "lab", "export")
	var v struct {
		Experiments []lab.Experiment `json:"experiments"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil || code != 0 || len(v.Experiments) != 1 {
		t.Errorf("json: kod=%d err=%v %s", code, err, out)
	}
	path := filepath.Join(home, "çıktı dosyası.csv")
	if code, _, errOut := run(t, "lab", "export", "--format", "csv", "--output", path); code != 0 {
		t.Fatalf("csv: kod=%d %s", code, errOut)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), "id1") || !strings.Contains(string(b), "NOT RUN") {
		t.Errorf("csv = %q, err = %v", b, err)
	}
	if code, _, _ := run(t, "lab", "export", "--output", filepath.Join(home, "yok", "a.json")); code != 4 {
		t.Errorf("yazılamayan çıktı: kod=%d", code)
	}
}
