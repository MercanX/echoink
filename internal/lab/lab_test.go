package lab

import (
	"bytes"
	"context"
	"encoding/csv"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"echoink/internal/audio"
	"echoink/internal/core"
	"echoink/internal/diag"
	"echoink/internal/stt"
)

func TestAccuracy(t *testing.T) {
	for _, tc := range []struct {
		name, ref, got, lang string
		wer, cer             float64
	}{
		{"yalnız biçim farkı", "Işık, İstanbul'da AÇIK!", "ışık istanbulda açık", "tr", 0, 0},
		{"bir sözcük yanlış", "bir iki üç dört", "bir iki uç dört", "tr", 0.25, 1.0 / 15},
		{"eksik sözcük", "bir iki", "bir", "tr", 0.5, 4.0 / 7},
		{"boş sonuç", "bir iki", "", "tr", 1, 1},
		{"eklenen sözcükler", "a", "a b c", "en", 2, 4},
		{"İngilizcede I", "I AM", "i am", "en", 0, 0},
	} {
		wer, cer, err := Accuracy(tc.ref, tc.got, tc.lang)
		if err != nil || math.Abs(wer-tc.wer) > 1e-9 || math.Abs(cer-tc.cer) > 1e-9 {
			t.Errorf("%s: wer=%v cer=%v err=%v", tc.name, wer, cer, err)
		}
	}
	if _, _, err := Accuracy(" ... ", "x", "tr"); core.KindOf(err) != core.KindInput {
		t.Errorf("boş referans: %v", err)
	}
}

func options(models ...string) STTOptions {
	s := make([]float32, audio.SampleRate)
	for i := range s {
		s[i] = float32(math.Sin(float64(i) / 10))
	}
	return STTOptions{Audio: audio.Clip{Samples: s}, Source: "file", Models: models, Language: "tr", Threads: 1, Runs: 2, Timeout: time.Second}
}

func TestMissingEngineIsRecordedAsNotRun(t *testing.T) {
	w, err := stt.NewWhisper(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store := Store{filepath.Join(t.TempDir(), "lab ğ")}
	err = RunSTT(context.Background(), w, diag.System{}, options("tiny", "base-q5_1"), store.Save)
	if core.KindOf(err) != core.KindNotReady {
		t.Errorf("err = %v", err)
	}
	list, err := store.All()
	if err != nil || len(list) != 2 {
		t.Fatalf("kayıt sayısı %d, err %v", len(list), err)
	}
	e := list[1]
	if e.Status != core.NotRun || e.Error == nil || len(e.Runs) != 0 || e.Output != nil || e.Quant != "q5_1" {
		t.Errorf("deney = %+v", e)
	}
	if e.Metrics.TotalMS.String() != core.NotRun || e.Metrics.WER.String() != core.NotRun {
		t.Errorf("ölçülmeyen değer sayı gibi göründü: %+v", e.Metrics)
	}
}

func TestSilentAudioCreatesNoExperiment(t *testing.T) {
	w, _ := stt.NewWhisper(t.TempDir())
	o := options("tiny")
	o.Audio.Samples = make([]float32, audio.SampleRate)
	err := RunSTT(context.Background(), w, diag.System{}, o, func(Experiment) error {
		t.Error("sessiz ses için deney oluştu")
		return nil
	})
	if core.KindOf(err) != core.KindInput {
		t.Errorf("err = %v", err)
	}
}

func sample() Experiment {
	o := options("base")
	o.Reference = "merhaba dünya"
	e := newExperiment(&stt.Whisper{}, diag.System{CPU: `İşlemci, "X"`, GPUs: []string{}}, o, "base",
		core.JobInfo{ID: "id1", Queued: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC), Started: time.Now()})
	e.fill(o, &stt.Result{
		Transcript: stt.Transcript{Text: "Merhaba dünya.", Language: "tr", Segments: []stt.Segment{}},
		Runs:       []time.Duration{500 * time.Millisecond, 200 * time.Millisecond},
		Total:      750 * time.Millisecond,
	})
	return e
}

func TestFillSeparatesColdAndWarm(t *testing.T) {
	e := sample()
	want := []Run{{"cold", core.Measured(500), core.Measured(0.5)}, {"warm", core.Measured(200), core.Measured(0.2)}}
	if !reflect.DeepEqual(e.Runs, want) {
		t.Errorf("runs = %+v", e.Runs)
	}
	m := e.Metrics
	if m.LoadMS.String() != core.NotAvailable || m.PeakRAMMB.String() != core.NotAvailable || m.VRAMMB.String() != core.NotAvailable {
		t.Errorf("aracın vermediği değerler N/A olmalı: %+v", m)
	}
	if m.WER != core.Measured(0) || m.Normalization == "" {
		t.Errorf("wer = %v", m.WER)
	}
}

func TestStoreRoundTripAndCorruptRecord(t *testing.T) {
	s := Store{t.TempDir()}
	e := sample()
	if err := s.Save(e); err != nil {
		t.Fatal(err)
	}
	list, err := s.All()
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0], e) {
		t.Fatalf("okunan kayıt farklı: %+v\nerr=%v", list, err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "z.json"), []byte("{yarım"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.All(); err == nil || !strings.Contains(err.Error(), "z.json") {
		t.Errorf("bozuk kayıt bildirilmedi: %v", err)
	}
}

func TestReadableCountsCorruptRecords(t *testing.T) {
	s := Store{filepath.Join(t.TempDir(), "lab [ğ]")} // [ ] kalıp sayılmamalı
	if list, corrupt, err := s.Readable(); err != nil || list == nil || len(list) != 0 || corrupt != 0 {
		t.Errorf("olmayan klasör = %v, %d, %v", list, corrupt, err)
	}
	for _, id := range []string{"3", "1"} {
		if err := s.Save(Experiment{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{"0.json": "{yarım", "2.json": "", "4.json": "null", "5.json": "{}", "not.txt": "x"} {
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list, corrupt, err := s.Readable()
	if err != nil || corrupt != 4 || len(list) != 2 || list[0].ID != "1" || list[1].ID != "3" {
		t.Errorf("kayıtlar = %+v, bozuk %d, %v", list, corrupt, err)
	}
	file := filepath.Join(s.Dir, "not.txt")
	if _, _, err := (Store{file}).Readable(); err == nil {
		t.Error("okunamayan klasör boş liste gibi göründü")
	}
}

func TestWriteCSV(t *testing.T) {
	missing := Experiment{ID: "id2", Status: core.NotRun, Error: &ErrorInfo{Kind: core.KindNotReady}}
	var b bytes.Buffer
	if err := WriteCSV(&b, []Experiment{sample(), missing}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "Merhaba") {
		t.Error("transkript CSV'ye yazıldı")
	}
	rows, err := csv.NewReader(&b).ReadAll()
	if err != nil || len(rows) != 4 {
		t.Fatalf("%d satır, err %v", len(rows), err)
	}
	cell := func(row int, name string) string {
		for i, h := range rows[0] {
			if h == name {
				return rows[row][i]
			}
		}
		t.Fatalf("sütun yok: %s", name)
		return ""
	}
	if cell(1, "phase") != "cold" || cell(2, "phase") != "warm" || cell(2, "elapsed_ms") != "200" || cell(1, "cpu") != `İşlemci, "X"` {
		t.Errorf("satırlar: %v", rows[1:3])
	}
	if cell(3, "elapsed_ms") != "NOT RUN" || cell(3, "wer") != "NOT RUN" || cell(1, "vram_mb") != "N/A" {
		t.Errorf("satır: %v", rows[3])
	}
}
