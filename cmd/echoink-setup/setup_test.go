package main

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const packaging = "../../packaging/"

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func zipOf(t *testing.T, files ...string) []byte { // ad, içerik, ad, içerik…
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		f, err := w.Create(files[i])
		if err == nil {
			_, err = io.WriteString(f, files[i+1])
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// script gerçek install.ps1'in parametre bölümünü taşır, gövdesi testindir:
// kurulum yapılmaz ama argümanlar gerçek betiğin beklediği adlarla bağlanır.
func script(t *testing.T, body string) string {
	t.Helper()
	head, _, ok := strings.Cut(read(t, packaging+"install.ps1"), `. "$PSScriptRoot\common.ps1"`)
	if !ok {
		t.Fatal("install.ps1 bölünemedi")
	}
	return head + "\n$ErrorActionPreference = 'Stop'\n" + body
}

// testInstaller gerçek Windows PowerShell'i boş bir TEMP ve veri klasörüyle kullanır.
func testInstaller(t *testing.T, payload []byte) (*installer, *bytes.Buffer) {
	t.Helper()
	temp := t.TempDir()
	t.Setenv("TEMP", temp)
	t.Setenv("TMP", temp)
	t.Setenv("ECHOINK_HOME", filepath.Join(t.TempDir(), "veri"))
	t.Setenv("PSModulePath", "")
	t.Cleanup(func() {
		if left, _ := filepath.Glob(filepath.Join(temp, "echoink-setup-*")); len(left) > 0 {
			t.Errorf("geçici klasör kaldı: %v", left)
		}
	})
	var log bytes.Buffer
	return &installer{payload: payload, shell: system(`WindowsPowerShell\v1.0\powershell.exe`), log: &log,
		free: func(string) (uint64, error) { return 100 << 30, nil }}, &log
}

func TestArguments(t *testing.T) {
	body := `New-Item -ItemType Directory -Force $InstallDir | Out-Null
"$Whisper|$($Models -join '+')|$Chatterbox|$NoShortcut|$Kit|$ReplaceManual|$InstallDir" | Set-Content -LiteralPath "$InstallDir\args.txt" -Encoding UTF8`
	in, log := testInstaller(t, zipOf(t, "install.ps1", script(t, body)))
	for _, c := range []struct {
		o    options
		want string
	}{
		{options{dictation: true}, "True|base|False|False||False|"},
		{options{speech: true}, "False|base|True|False||False|"},
		{options{dictation: true, speech: true, noShortcut: true}, "True|base|True|True||False|"},
	} {
		// Kabuktan geçseydi bozulacak veya çalışacak bir ad.
		c.o.dir = filepath.Join(t.TempDir(), "Işık & $(exit 7); 'x' `y")
		if res := in.run(context.Background(), c.o, func(step) {}); res != "" {
			t.Fatalf("%+v: %s\n%s", c.o, res, log)
		}
		got := strings.TrimSpace(strings.TrimPrefix(read(t, filepath.Join(c.o.dir, "args.txt")), "\ufeff"))
		if got != c.want+c.o.dir {
			t.Errorf("betiğe giden: %q, beklenen: %q", got, c.want+c.o.dir)
		}
	}
}

// Gerçek indirme işlevi kapalı bir yerel porta yönlendirilir; ağa çıkılmaz.
func TestNetworkError(t *testing.T) {
	body := `. "$PSScriptRoot\common.ps1"
Get-PinnedFile 'https://127.0.0.1:9/ggml-base.bin' "$InstallDir\ggml-base.bin" ('0' * 64)`
	in, log := testInstaller(t, zipOf(t, "install.ps1", script(t, body), "common.ps1", read(t, packaging+"common.ps1")))
	var last step
	dir := t.TempDir()
	res := in.run(context.Background(), options{dir: dir, dictation: true}, func(s step) { last = s })
	if res != failNetwork {
		t.Errorf("sonuç: %q\n%s", res, log)
	}
	if last.phase != "dictation" || last.file != "ggml-base.bin" {
		t.Errorf("inen dosya gösterilmedi: %+v", last)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("yarım dosya kaldı: %v", left)
	}
}

func TestCancelStopsChildren(t *testing.T) {
	body := `$p = Start-Process ping.exe -ArgumentList '-n 120 127.0.0.1' -PassThru -WindowStyle Hidden
"$PID $($p.Id)" | Set-Content -LiteralPath "$InstallDir\pid.tmp" -Encoding ASCII
Move-Item -LiteralPath "$InstallDir\pid.tmp" -Destination "$InstallDir\pid.txt"
Wait-Process -Id $p.Id`
	in, log := testInstaller(t, zipOf(t, "install.ps1", script(t, body)))
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan failure, 1)
	go func() {
		result <- in.run(ctx, options{dir: dir, dictation: true}, func(step) {})
	}()
	pids := ""
	for end := time.Now().Add(30 * time.Second); pids == "" && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		b, _ := os.ReadFile(filepath.Join(dir, "pid.txt"))
		pids = string(b)
	}
	var procs []syscall.Handle
	for _, f := range strings.Fields(pids) {
		id, _ := strconv.Atoi(f)
		h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(id))
		if err != nil {
			t.Fatal(err)
		}
		defer syscall.CloseHandle(h)
		procs = append(procs, h)
	}
	cancel()
	if res := <-result; res != failCanceled || len(procs) != 2 {
		t.Fatalf("sonuç: %q, süreçler: %q\n%s", res, pids, log)
	}
	for i, h := range procs {
		if ev, _ := syscall.WaitForSingleObject(h, 3000); ev != syscall.WAIT_OBJECT_0 {
			t.Errorf("%d. süreç iptalden sonra çalışıyor", i+1)
		}
	}
}

func TestUnsafePackage(t *testing.T) {
	for _, name := range []string{`..\kacak.txt`, "../kacak.txt", "a/../../kacak.txt", `C:\kacak.txt`, "/kacak.txt", `\\sunucu\pay\kacak.txt`, "install.ps1:gizli", "NUL"} {
		parent := t.TempDir()
		dir := filepath.Join(parent, "paket")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := extract(zipOf(t, "once.txt", "x", name, "x"), dir); err == nil {
			t.Errorf("%q kabul edildi", name)
		}
		if in, _ := os.ReadDir(dir); len(in) != 0 {
			t.Errorf("%q: reddedilen paketten dosya yazıldı", name)
		}
		if out, _ := os.ReadDir(parent); len(out) != 1 {
			t.Errorf("%q klasörün dışına yazdı", name)
		}
	}
	dir := t.TempDir()
	if err := extract(zipOf(t, `tools\uv.exe`, "içerik"), dir); err != nil || read(t, filepath.Join(dir, "tools", "uv.exe")) != "içerik" {
		t.Errorf("ters eğik çizgili ad açılamadı: %v", err)
	}
}

func TestUnusablePackage(t *testing.T) {
	for name, data := range map[string][]byte{"boş": nil, "bozuk": []byte("zip değil"), "betiksiz": zipOf(t, "a.txt", "x"), "kaçak": zipOf(t, "install.ps1", "", "../a", "x")} {
		in, _ := testInstaller(t, data)
		if res := in.run(context.Background(), options{dir: t.TempDir(), dictation: true}, func(step) {}); res != failPackage {
			t.Errorf("%s paket: %q", name, res)
		}
	}
}

func TestDiskSpaceIsCheckedFirst(t *testing.T) {
	in, _ := testInstaller(t, zipOf(t, "install.ps1", "throw 'calismamaliydi'"))
	in.free = func(string) (uint64, error) { return 5 << 30, nil }
	if res := in.run(context.Background(), options{dir: t.TempDir(), dictation: true, speech: true}, func(step) {}); res != failDisk {
		t.Errorf("5 GB ile seslendirme: %q", res)
	}
}

// Betiklerdeki hata metni değişirse kullanıcı sade açıklamayı göremez.
func TestScriptMessagesAreKnown(t *testing.T) {
	scripts := read(t, packaging+"common.ps1") + read(t, packaging+"install.ps1") + read(t, packaging+"install-whisper.ps1") + read(t, packaging+"install-chatterbox.ps1")
	for text, want := range map[string]failure{
		"once Echoink'i kapatin":                     failRunning,
		"program klasoru kullanimda":                 failRunning,
		"SHA-256 uyusmuyor":                          failDamaged,
		"paket dosyasi eksik veya bozuk":             failPackage,
		"eksik DLL":                                  failRuntime,
		"klasor bos degil ve Echoink kurulumu degil": failFolder,
		"isaretsiz (elle kurulmus) klasor var":       failFolder,
		"indirme tamamlanmadi (curl kodu ":           failNetwork,
	} {
		if !strings.Contains(scripts, text) {
			t.Errorf("betiklerde artık yok: %q", text)
		}
		if got := explain("satir\n" + strings.ReplaceAll(text, " ", "\r\n") + "6)"); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	for text, want := range map[string]failure{
		"indirme tamamlanmadi (curl kodu 23).":                            failDisk,
		"error: Failed to fetch\npaket kurulumu tamamlanmadi (uv kodu 2)": failNetwork,
		"paket kurulumu tamamlanmadi (uv kodu 1)":                         failUnknown,
		"baska bir sey": failUnknown,
	} {
		if got := explain(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	for _, text := range []string{`"indiriliyor: $Source"`, `"whisper hazir`, "(uv kodu "} {
		if !strings.Contains(scripts, text) {
			t.Errorf("ilerleme metni betiklerde artık yok: %q", text)
		}
	}
}

func TestProgress(t *testing.T) {
	var log bytes.Buffer
	var got []step
	tr := &tracker{log: &log, show: func(s step) { got = append(got, s) }, download: "dictation", speechNext: true}
	for _, part := range []string{"indiriliyor: https://x/ggml-base.bin\r\n  % Total    % Received % Xferd\r\n",
		"\r  0     0    0     0    0     0      0      0 --:--:-- --:--:-- --:--:--     0", "\r 42  141M   42 59.2M    0     0  10.1M      0  0:00:14",
		"\r100  141M  100  141M    0     0  10.1M      0  0:00:14\r\nwhisper hazir: base\nindiriliyor: https://x/python.zip\n"} {
		_, _ = tr.Write([]byte(part))
	}
	want := []step{{"dictation", "ggml-base.bin", 0}, {"dictation", "ggml-base.bin", 42}, {"dictation", "", -1}, {"speech", "", -1}, {"speech", "python.zip", 0}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, beklenen %+v", i, got[i], want[i])
		}
	}
	if strings.Contains(log.String(), "59.2M") {
		t.Error("ilerleme satırları günlüğü dolduruyor")
	}
}

func TestLicenseText(t *testing.T) {
	text, err := licenseText(zipOf(t, "licenses.md", "liste", `licenses\go.txt`, "go metni", `licenses\echoink.txt`, "echoink metni"))
	if err != nil || !strings.Contains(text, "liste") || !strings.Contains(text, "go metni") || !strings.Contains(text, "echoink metni") {
		t.Errorf("%q, %v", text, err)
	}
	if _, err := licenseText(zipOf(t, "licenses.md", "liste", "licenses/go.txt", "go metni")); err == nil {
		t.Error("eksik Echoink metni bildirilmedi")
	}
}

func TestTexts(t *testing.T) {
	tr, en := texts["tr"], texts["en"]
	if len(tr) != len(en) {
		t.Errorf("tr %d, en %d metin", len(tr), len(en))
	}
	for key := range tr {
		if tr[key] == "" || en[key] == "" {
			t.Errorf("eksik metin: %s", key)
		}
	}
	for _, f := range []failure{failCanceled, failNetwork, failDisk, failRunning, failDamaged, failRuntime, failFolder, failPackage, failUnknown} {
		if tr["fail."+string(f)] == "" {
			t.Errorf("açıklaması olmayan hata: %s", f)
		}
	}
}

// --- Pencere (ekranda gösterilmez) ---

func hidden(t *testing.T, lang string) *setup {
	t.Helper()
	runtime.LockOSThread()
	s := newSetup(&installer{}, options{dir: `C:\deneme`}, texts[lang], `C:\gunluk.log`)
	s.ask = func(string) bool { t.Error("beklenmeyen soru"); return false }
	s.launch = func(p string, _ ...string) error { t.Errorf("beklenmeyen program: %s", p); return nil }
	if err := s.create(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		procDestroyWindow.Call(s.hwnd)
		active = nil
		runtime.UnlockOSThread()
	})
	return s
}

func (s *setup) text(id int) string {
	buf := make([]uint16, 1024)
	send(s.ctl[id], 0x000D /* WM_GETTEXT */, uintptr(len(buf)), ptr(buf))
	return syscall.UTF16ToString(buf)
}

func (s *setup) shown(id int) bool {
	style, _, _ := user32.NewProc("GetWindowLongPtrW").Call(s.ctl[id], ^uintptr(15))
	return uint32(style)&wsVisible != 0
}

func until(t *testing.T, s *setup, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if s.drain(); ok() {
			return
		}
	}
	t.Fatalf("beklenen durum oluşmadı; durum: %q", s.text(idStatus))
}

// Uzayan bir metin pencerede sessizce kesilir; her metin kendi alanına sığmalı.
func TestTextsFit(t *testing.T) {
	for _, lang := range []string{"tr", "en"} {
		t.Run(lang, func(t *testing.T) {
			s := hidden(t, lang)
			fits := func(id int, name string) {
				var box winRect
				user32.NewProc("GetClientRect").Call(s.ctl[id], uintptr(unsafe.Pointer(&box)))
				dc, _, _ := user32.NewProc("GetDC").Call(s.ctl[id])
				defer user32.NewProc("ReleaseDC").Call(s.ctl[id], dc)
				gdi32.NewProc("SelectObject").Call(dc, send(s.ctl[id], 0x31 /* WM_GETFONT */, 0, 0))
				need := winRect{right: box.right}
				// DT_WORDBREAK | DT_EXPANDTABS | DT_CALCRECT | DT_NOPREFIX
				user32.NewProc("DrawTextW").Call(dc, uintptr(unsafe.Pointer(utf16ptr(s.text(id)))), ^uintptr(0), uintptr(unsafe.Pointer(&need)), 0xC50)
				if need.bottom == 0 || need.bottom > box.bottom || need.right > box.right {
					t.Errorf("%s sığmıyor: gereken %dx%d, alan %dx%d", name, need.right, need.bottom, box.right, box.bottom)
				}
			}
			fits(idIntro, "intro")
			fits(idDictationDetail, "dictation.detail")
			fits(idSpeechDetail, "speech.detail")
			for key, text := range s.t {
				if key == "ready" || key == "choose" || key == "canceling" || key == "done" || strings.HasPrefix(key, "phase.") || strings.HasPrefix(key, "fail.") || strings.HasSuffix(key, ".failed") {
					s.status(text)
					fits(idStatus, key)
				}
			}
			s.show(step{"speech", "python-3.11.9-embed-amd64.zip", 100})
			fits(idStatus, "download")
		})
	}
}

func TestWindowInstallsAndOpens(t *testing.T) {
	s := hidden(t, "tr")
	var got options
	s.install = func(_ context.Context, o options, show func(step)) failure {
		got = o
		show(step{"dictation", "ggml-base.bin", 40})
		return ""
	}
	s.command(idInstall)
	until(t, s, func() bool { return s.state == finished })
	if !got.dictation || got.speech || got.dir != `C:\deneme` {
		t.Errorf("varsayılan seçim: %+v", got)
	}
	if s.text(idStatus) != texts["tr"]["done"] || s.text(idInstall) != texts["tr"]["open"] {
		t.Errorf("%q, %q", s.text(idStatus), s.text(idInstall))
	}
	opened := ""
	s.launch = func(p string, _ ...string) error { opened = p; return nil }
	s.command(idInstall)
	if opened != `C:\deneme\echoink-desktop.exe` {
		t.Errorf("açılan: %q", opened)
	}
}

func TestWindowErrorAndRetry(t *testing.T) {
	s := hidden(t, "en")
	send(s.ctl[idDictation], bmSetCheck, 0, 0)
	s.command(idInstall)
	if s.state != idle || s.text(idStatus) != texts["en"]["choose"] {
		t.Error("seçimsiz kurulum başladı")
	}
	send(s.ctl[idSpeech], bmSetCheck, 1, 0)
	runs := 0
	s.install = func(_ context.Context, o options, _ func(step)) failure {
		if runs++; !o.speech || o.dictation {
			t.Errorf("seçim: %+v", o)
		}
		return failNetwork
	}
	for want := 1; want <= 2; want++ {
		s.command(idInstall)
		until(t, s, func() bool { return s.state == idle })
		if runs != want || s.text(idStatus) != texts["en"]["fail.network"] || !s.shown(idLog) {
			t.Errorf("%d. deneme: %d, %q", want, runs, s.text(idStatus))
		}
	}
}

func TestWindowCancel(t *testing.T) {
	s := hidden(t, "tr")
	s.install = func(ctx context.Context, _ options, _ func(step)) failure { <-ctx.Done(); return failCanceled }
	s.command(idInstall)
	answer, asked := false, 0
	s.ask = func(string) bool { asked++; return answer }
	s.command(idCancel)
	if s.stopping || asked != 1 {
		t.Error("vazgeçilen iptal kurulumu durdurdu")
	}
	answer = true
	s.command(idCancel)
	until(t, s, func() bool { return s.state == idle })
	if s.text(idStatus) != texts["tr"]["fail.canceled"] || s.shown(idLog) {
		t.Errorf("durum: %q", s.text(idStatus))
	}
}
