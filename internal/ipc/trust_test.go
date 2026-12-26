package ipc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"echoink/internal/app"
	"echoink/internal/core"
)

const (
	lowIntegrity = "S-1-16-4096"
	lowServerEnv = "ECHOINK_TEST_IPC_LOW" // açılacak borunun adı
	lowTargetEnv = "ECHOINK_TEST_IPC_TARGET"
)

func TestMain(m *testing.M) {
	if name := os.Getenv(lowServerEnv); name != "" {
		os.Exit(lowServer(name, os.Getenv(lowTargetEnv)))
	}
	os.Exit(m.Run())
}

// lowServer düşük bütünlükteki yardımcı süreçtir: target sunucusuna bağlanmayı
// dener, sonra name borusunu açıp iki istemciden gelen bayt sayısını yazar.
func lowServer(name, target string) int {
	p, err := openPipe(target)
	if err == nil {
		p.close()
	}
	fmt.Println("reddedildi:", errors.Is(err, syscall.ERROR_ACCESS_DENIED))
	id, err := currentIdentity()
	if err == nil {
		p, err = createPipe(name, id, true)
	}
	if err != nil {
		fmt.Println("açılamadı:", err)
		return 1
	}
	fmt.Println("hazır:", id.integrity)
	for range 2 {
		if err := p.accept(p.abort); err != nil && err != errNoData {
			fmt.Println("accept:", err)
			return 1
		}
		n, _ := io.Copy(io.Discard, soon(p))
		p.disconnect()
		fmt.Println("bayt:", n)
	}
	return 0
}

// lowToken bu sürecin belirtecinin düşük bütünlüklü kopyasıdır.
func lowToken() (syscall.Token, error) {
	process, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, err
	}
	var own, low syscall.Token
	if err := syscall.OpenProcessToken(process, syscall.TOKEN_DUPLICATE|syscall.TOKEN_QUERY, &own); err != nil {
		return 0, err
	}
	defer own.Close()
	const maximumAllowed, securityImpersonation, tokenPrimary = 0x02000000, 2, 1
	if r, _, err := advapi32.NewProc("DuplicateTokenEx").Call(uintptr(own), maximumAllowed, 0, securityImpersonation, tokenPrimary, uintptr(unsafe.Pointer(&low))); r == 0 {
		return 0, err
	}
	sid, err := syscall.StringToSid(lowIntegrity)
	if err != nil {
		low.Close()
		return 0, err
	}
	label := syscall.SIDAndAttributes{Sid: sid, Attributes: 0x20} // SE_GROUP_INTEGRITY
	if r, _, err := advapi32.NewProc("SetTokenInformation").Call(uintptr(low), tokenIntegrityLevel, uintptr(unsafe.Pointer(&label)), unsafe.Sizeof(label)+uintptr(sid.Len())); r == 0 {
		low.Close()
		return 0, err
	}
	return low, nil
}

// Aynı kullanıcının düşük bütünlükteki gerçek süreci ne uygulamaya bağlanabilir
// ne de onun yerine geçip içerik alabilir.
func TestLowIntegrityProcess(t *testing.T) {
	_, target := start(t, fake{}, defaultLimits)
	token, err := lowToken()
	if err != nil {
		t.Skipf("NOT RUN: düşük bütünlüklü belirteç hazırlanamadı: %v", err)
	}
	defer token.Close()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	id := self(t)
	c := &Client{name: pipeName(id, t.TempDir()), id: id, lim: defaultLimits}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), lowServerEnv+"="+c.name, lowTargetEnv+"="+target.name)
	cmd.SysProcAttr = &syscall.SysProcAttr{Token: token, HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skipf("NOT RUN: düşük bütünlüklü süreç açılamadı: %v", err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	lines := bufio.NewScanner(out)
	expect := func(want string) {
		t.Helper()
		lines.Scan()
		if got := strings.TrimSpace(lines.Text()); got != want {
			t.Fatalf("yardımcı süreç %q yazdı, beklenen %q", got, want)
		}
	}
	expect("reddedildi: true")
	expect("hazır: " + lowIntegrity)

	p, err := openPipe(c.name)
	if err != nil {
		t.Fatal(err)
	}
	server, err := p.server()
	p.close()
	if err != nil || server.user != id.user || server.integrity != lowIntegrity {
		t.Errorf("sunucu kimliği = %+v, %v", server, err)
	}
	expect("bayt: 0")
	c.Connected = func() { t.Error("Connected çağrıldı") }
	if _, err := c.Speak(context.Background(), app.TTSRequest{Text: "gizli"}); core.CodeOf(err) != CodeUntrusted || !NotSent(err) {
		t.Errorf("hata = %v", err)
	}
	expect("bayt: 0")
	alive(t, target)
}

// Süreç denetimi geçse de düşük etiketli boru nesnesine içerik gitmez; süreç
// kimliğinin yeniden kullanılması böyle görünür.
func TestLowIntegrityPipe(t *testing.T) {
	low := self(t)
	low.integrity = lowIntegrity
	got := make(chan int64, 1)
	c := impostorAs(t, low, defaultLimits, func(p *pipe) {
		n, _ := io.Copy(io.Discard, soon(p))
		got <- n
	})
	if _, err := c.Transcribe(context.Background(), clip); core.CodeOf(err) != CodeUntrusted || !NotSent(err) {
		t.Errorf("hata = %v", err)
	}
	if n := <-got; n != 0 {
		t.Errorf("düşük etiketli boruya %d bayt gitti", n)
	}
}

func TestTrusted(t *testing.T) {
	const (
		user, admins      = "S-1-5-21-1-2-3-1001", "S-1-5-32-544"
		low, medium, high = lowIntegrity, "S-1-16-8192", "S-1-16-12288"
	)
	for _, x := range []struct {
		name                                 string
		mine, server, integrity, owner, label string
		want                                 bool
	}{
		{"aynı düzey", medium, user, medium, user, medium, true},
		{"yükseltilmiş uygulama", medium, user, high, user, high, true},
		{"düşük süreç", medium, user, low, user, medium, false},
		{"düşük boru", medium, user, medium, user, low, false},
		{"yükseltilmiş komut, sıradan uygulama", high, user, medium, user, medium, false},
		{"etiketsiz boru", medium, user, medium, user, "", false},
		{"okunamayan süreç düzeyi", medium, user, "", user, medium, false},
		{"okunamayan kendi düzeyi", "", user, medium, user, medium, false},
		{"bozuk düzey", medium, user, "S-1-16-x", user, medium, false},
		{"başka kullanıcının süreci", medium, "S-1-5-18", high, user, medium, false},
		{"başka kullanıcının borusu", medium, user, medium, "S-1-5-18", medium, false},
		{"sahibi Administrators", high, user, high, admins, high, false},
		{"okunamayan sahip", medium, user, medium, "", medium, false},
	} {
		me, server := identity{user: user, integrity: x.mine}, identity{user: x.server, integrity: x.integrity}
		if got := trusted(me, server, x.owner, x.label); got != x.want {
			t.Errorf("%s: %v", x.name, got)
		}
	}
	if trusted(identity{integrity: medium}, identity{integrity: medium}, "", medium) {
		t.Error("kullanıcısı okunamayan kimlikler eşit sayıldı")
	}
}
