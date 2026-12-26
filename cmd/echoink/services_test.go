package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	service "echoink/internal/app"
	"echoink/internal/core"
	"echoink/internal/stt"
)

// Pano gerçek değildir; bu test Windows panosuna dokunmaz.
func TestSTTClipboard(t *testing.T) {
	for name, tc := range map[string]struct {
		ask     bool
		fail    error
		copies  int
		copied  bool
		errCode string
	}{
		"istenmedi": {false, nil, 0, false, ""},
		"istendi":   {true, nil, 1, true, ""},
		"hata":      {true, errors.New("pano meşgul"), 1, false, "clipboard_failed"},
	} {
		t.Run(name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			var got []string
			a := &app{out: &out, err: &errOut, json: true, copy: func(s string) error { got = append(got, s); return tc.fail }}
			err := a.sttResult(&service.STTResult{Transcript: stt.Transcript{Text: "ışık"}}, false, tc.ask)
			if (err != nil) != (tc.fail != nil) || len(got) != tc.copies || tc.copies == 1 && got[0] != "ışık" {
				t.Errorf("hata %v, kopyalanan %q", err, got)
			}
			var v struct {
				Text   string
				Copied bool
				Error  struct{ Code string }
			}
			if err := json.Unmarshal(out.Bytes(), &v); err != nil || v.Text != "ışık" || v.Copied != tc.copied || v.Error.Code != tc.errCode {
				t.Errorf("çıktı %+v, %v", v, err)
			}
		})
	}
}

func TestNewOptionsRejectBadUse(t *testing.T) {
	home := emptyHome(t)
	for _, c := range []struct {
		exit int
		code string
		args []string
	}{
		{2, "usage", []string{"stt", "--file", "a.wav", "--mic", "x"}},
		{2, "usage", []string{"stt", "--file", "a.wav", "--threads", "0"}},
		{2, "usage", []string{"tts", "--text", "a", "--output", "a.wav", "--seed", "x"}},
		{2, "usage", []string{"models", "install"}},
		{2, "model_unknown", []string{"models", "install", "--name", "yok"}},
		{2, "threads_invalid", []string{"settings", "set", "--threads", "-1"}},
		{8, "microphone_not_found", []string{"settings", "set", "--microphone", "olmayan-kimlik"}},
		{2, "consent_required", []string{"voice", "add", "--name", "Ses", "--sample", "a.wav"}},
		{2, "usage", []string{"voice", "add", "--name", "Ses", "--sample", "a.wav", "--consent", "--consent-lang", "de"}},
	} {
		exit, out, _ := run(t, append(c.args, "--json")...)
		var v struct{ Error struct{ Code string } }
		if err := json.Unmarshal([]byte(out), &v); err != nil || exit != c.exit || v.Error.Code != c.code {
			t.Errorf("%v: çıkış %d, %q, %v", c.args, exit, out, err)
		}
	}
	if _, err := os.Stat(home + "/config/settings.json"); !os.IsNotExist(err) {
		t.Errorf("hatalı ayar kaydedildi: %v", err)
	}
}

func TestThreadsSetting(t *testing.T) {
	emptyHome(t)
	if exit, _, errOut := run(t, "settings", "set", "--threads", "1", "--microphone", "-"); exit != 0 {
		t.Fatalf("çıkış %d %s", exit, errOut)
	}
	if _, out, _ := run(t, "settings", "show", "--json"); !strings.Contains(out, `"stt_threads": 1`) {
		t.Errorf("ayar = %s", out)
	}
}

func TestErrorInfoKeepsKindAsCode(t *testing.T) {
	if i := errorInfo(core.Errorf(core.KindInput, "x")); i.Kind != core.KindInput || i.Code != "input" {
		t.Errorf("%+v", i)
	}
}
