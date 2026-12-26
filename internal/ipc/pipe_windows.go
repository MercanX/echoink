package ipc

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procCreateNamedPipe     = kernel32.NewProc("CreateNamedPipeW")
	procConnectNamedPipe    = kernel32.NewProc("ConnectNamedPipe")
	procDisconnectNamedPipe = kernel32.NewProc("DisconnectNamedPipe")
	procWaitNamedPipe       = kernel32.NewProc("WaitNamedPipeW")
	procPipeServerProcess   = kernel32.NewProc("GetNamedPipeServerProcessId")
	procSessionOfProcess    = kernel32.NewProc("ProcessIdToSessionId")
	procCreateEvent         = kernel32.NewProc("CreateEventW")
	procSetEvent            = kernel32.NewProc("SetEvent")
	procResetEvent          = kernel32.NewProc("ResetEvent")
	procWaitMultiple        = kernel32.NewProc("WaitForMultipleObjects")
	procOverlappedResult    = kernel32.NewProc("GetOverlappedResult")
	procParseSDDL           = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

const (
	pipeDuplex       = 0x00000003
	pipeFirst        = 0x00080000 // FILE_FLAG_FIRST_PIPE_INSTANCE
	fileOverlapped   = 0x40000000
	pipeRejectRemote = 0x00000008
	// sqosAnonymous sunucunun istemciyi taklit etmesini önler:
	// SECURITY_SQOS_PRESENT | SECURITY_ANONYMOUS.
	sqosAnonymous = 0x00100000

	processQueryLimited = 0x1000
	tokenIntegrityLevel = 25

	errPipeBusy         = syscall.Errno(231)
	errNoData           = syscall.Errno(232)
	errPipeNotConnected = syscall.Errno(233)
	errPipeConnected    = syscall.Errno(535)

	bufferSize = 64 << 10
)

var (
	errAborted  = errors.New("bağlantı işlemi kesildi")
	errDeadline = errors.New("bağlantı işlemi süresinde bitmedi")
)

// identity bu sürecin kullanıcısı, bütünlük düzeyi ve Windows oturumudur.
type identity struct {
	user, integrity string // SID metni
	session         uint32
}

func currentIdentity() (id identity, err error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return id, err
	}
	defer token.Close()
	if id.user, err = tokenUser(token); err != nil {
		return id, err
	}
	var buf [32]uint64 // TOKEN_MANDATORY_LABEL ve ardından SID
	var n uint32
	if err := syscall.GetTokenInformation(token, tokenIntegrityLevel, (*byte)(unsafe.Pointer(&buf[0])), uint32(unsafe.Sizeof(buf)), &n); err != nil {
		return id, err
	}
	id.integrity, err = (*syscall.SIDAndAttributes)(unsafe.Pointer(&buf[0])).Sid.String()
	runtime.KeepAlive(&buf)
	if err != nil {
		return id, err
	}
	if r, _, err := procSessionOfProcess.Call(uintptr(os.Getpid()), uintptr(unsafe.Pointer(&id.session))); r == 0 {
		return id, err
	}
	return id, nil
}

func tokenUser(token syscall.Token) (string, error) {
	u, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String()
}

// pipeName kullanıcıyı, oturumu ve veri kökünü ayırır. Yol yalnız özet olarak
// ada girer, çünkü boru adlarını bütün kullanıcılar listeleyebilir.
func pipeName(id identity, home string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s", id.user, id.session, strings.ToLower(realPath(home)))))
	return `\\.\pipe\echoink-` + hex.EncodeToString(sum[:16])
}

// realPath aynı klasörün kısa ad, bağlantı ve harf farklarını giderir. Klasör
// henüz yoksa var olan en yakın üst klasör çözülür; ad sonradan değişmez.
func realPath(path string) string {
	path = filepath.Clean(path)
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	if dir := filepath.Dir(path); dir != path {
		return filepath.Join(realPath(dir), filepath.Base(path))
	}
	return path
}

// securityText borunun güvenlik tanımıdır: sahibi ve erişebilen tek hesap
// geçerli kullanıcıdır. Etiket daha düşük bütünlükteki süreçleri de dışarıda
// tutar; ör. yönetici olarak açılmış uygulamaya sıradan süreç iş veremez.
func securityText(id identity) string {
	return fmt.Sprintf("O:%sD:P(A;;GA;;;%s)S:(ML;;NRNW;;;%s)", id.user, id.user, id.integrity)
}

// half bir yöndeki tek işlemdir. İşlem sürerken çekirdek ov ve buf'a yazar; ikisi
// de öbekte durur ve transfer işlem bitmeden dönmez.
type half struct {
	ov    syscall.Overlapped
	event syscall.Handle
	buf   []byte
}

// pipe borunun bir ucudur. Aynı anda bir okuma ve bir yazma yapılabilir.
type pipe struct {
	h      syscall.Handle
	abort  syscall.Handle // interrupt işaretler
	rd, wr *half
}

func newEvent() (syscall.Handle, error) {
	r, _, err := procCreateEvent.Call(0, 1 /* elle sıfırlanır */, 0, 0)
	if r == 0 {
		return 0, err
	}
	return syscall.Handle(r), nil
}

// newPipe h'yi devralır; hata verirse kapatır.
func newPipe(h syscall.Handle) (*pipe, error) {
	p := &pipe{h: h, rd: &half{buf: make([]byte, bufferSize)}, wr: &half{buf: make([]byte, bufferSize)}}
	for _, e := range []*syscall.Handle{&p.abort, &p.rd.event, &p.wr.event} {
		var err error
		if *e, err = newEvent(); err != nil {
			p.close()
			return nil, err
		}
	}
	return p, nil
}

// close süren işlem yokken çağrılır.
func (p *pipe) close() {
	for _, h := range []syscall.Handle{p.h, p.abort, p.rd.event, p.wr.event} {
		if h != 0 {
			_ = syscall.CloseHandle(h)
		}
	}
}

func (p *pipe) interrupt() { procSetEvent.Call(uintptr(p.abort)) }

// createPipe sunucu ucunu oluşturur. first ise ad başkasındayken hata verir.
func createPipe(name string, id identity, first bool) (*pipe, error) {
	text, err := syscall.UTF16PtrFromString(securityText(id))
	if err != nil {
		return nil, err
	}
	var sd uintptr
	if r, _, err := procParseSDDL.Call(uintptr(unsafe.Pointer(text)), 1, uintptr(unsafe.Pointer(&sd)), 0); r == 0 {
		return nil, err
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	sa := syscall.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	path, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	mode := uintptr(pipeDuplex | fileOverlapped)
	if first {
		mode |= pipeFirst
	}
	r, _, err := procCreateNamedPipe.Call(uintptr(unsafe.Pointer(path)), mode, pipeRejectRemote,
		maxConnections, bufferSize, bufferSize, 0, uintptr(unsafe.Pointer(&sa)))
	if h := syscall.Handle(r); h != syscall.InvalidHandle {
		return newPipe(h)
	}
	return nil, err
}

// accept istemci bekler; abort işaretlenirse errAborted döner.
func (p *pipe) accept(abort syscall.Handle) error {
	_, err := p.transfer(p.rd, abort, time.Time{}, func(ov *syscall.Overlapped) error {
		if r, _, err := procConnectNamedPipe.Call(uintptr(p.h), uintptr(unsafe.Pointer(ov))); r == 0 {
			return err
		}
		return nil
	})
	if err == errPipeConnected { // istemci çağrıdan önce bağlandı
		return nil
	}
	return err
}

// disconnect istemciyi koparır ve ucu yeni istemciye hazırlar. Okunmamış veri
// silinir.
func (p *pipe) disconnect() {
	procDisconnectNamedPipe.Call(uintptr(p.h))
	procResetEvent.Call(uintptr(p.abort))
}

// openPipe çalışan sunucuya bağlanır.
func openPipe(name string) (*pipe, error) {
	path, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_EXISTING, fileOverlapped|sqosAnonymous, 0)
	if err != nil {
		return nil, err
	}
	return newPipe(h)
}

// waitPipe dolu borunun boşalmasını en çok d kadar bekler.
func waitPipe(name string, d time.Duration) {
	if path, err := syscall.UTF16PtrFromString(name); err == nil {
		procWaitNamedPipe.Call(uintptr(unsafe.Pointer(path)), uintptr(max(d.Milliseconds(), 1)))
	}
}

// serverUser borunun öbür ucundaki sürecin kullanıcısıdır.
func (p *pipe) serverUser() (string, error) {
	var pid uint32
	if r, _, err := procPipeServerProcess.Call(uintptr(p.h), uintptr(unsafe.Pointer(&pid))); r == 0 {
		return "", err
	}
	proc, err := syscall.OpenProcess(processQueryLimited, false, pid)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(proc)
	var token syscall.Token
	if err := syscall.OpenProcessToken(proc, syscall.TOKEN_QUERY, &token); err != nil {
		return "", err
	}
	defer token.Close()
	return tokenUser(token)
}

// transfer bir işlemi başlatır ve bitmesini bekler. abort işaretlenir veya süre
// dolarsa işlemi iptal eder ve çekirdek belleği bırakana kadar bekler. Sıfır
// deadline süresizdir.
func (p *pipe) transfer(o *half, abort syscall.Handle, deadline time.Time, start func(*syscall.Overlapped) error) (int, error) {
	if s, _ := syscall.WaitForSingleObject(abort, 0); s == syscall.WAIT_OBJECT_0 {
		return 0, errAborted
	}
	wait := uint32(syscall.INFINITE)
	if !deadline.IsZero() {
		left := time.Until(deadline)
		if left <= 0 {
			return 0, errDeadline
		}
		wait = uint32(min(left.Milliseconds()+1, math.MaxInt32))
	}
	o.ov = syscall.Overlapped{HEvent: o.event}
	err := start(&o.ov)
	if err != nil && err != syscall.ERROR_IO_PENDING {
		return 0, err
	}
	var failure error
	if err != nil {
		handles := [2]syscall.Handle{o.event, abort}
		switch r, _, err := procWaitMultiple.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, uintptr(wait)); uint32(r) {
		case syscall.WAIT_OBJECT_0:
		case syscall.WAIT_OBJECT_0 + 1:
			failure = errAborted
		case syscall.WAIT_TIMEOUT:
			failure = errDeadline
		default:
			failure = err
		}
		if failure != nil {
			_ = syscall.CancelIoEx(p.h, &o.ov)
		}
	}
	var n uint32
	r, _, err := procOverlappedResult.Call(uintptr(p.h), uintptr(unsafe.Pointer(&o.ov)), uintptr(unsafe.Pointer(&n)), 1)
	switch {
	case failure != nil:
		return 0, failure
	case r == 0:
		return 0, err
	}
	return int(n), nil
}

// stream borunun abort ve deadline ile sınırlı okuma ve yazma görünümüdür.
type stream struct {
	p        *pipe
	abort    syscall.Handle
	deadline time.Time
}

// Read karşı uç kapanınca io.EOF döner.
func (s stream) Read(b []byte) (int, error) {
	o := s.p.rd
	n, err := s.p.transfer(o, s.abort, s.deadline, func(ov *syscall.Overlapped) error {
		var done uint32
		return syscall.ReadFile(s.p.h, o.buf[:min(len(b), len(o.buf))], &done, ov)
	})
	if err == syscall.ERROR_BROKEN_PIPE || err == errPipeNotConnected || err == errNoData {
		err = io.EOF
	}
	return copy(b, o.buf[:n]), err
}

func (s stream) Write(b []byte) (int, error) {
	o, sent := s.p.wr, 0
	for sent < len(b) {
		size := copy(o.buf, b[sent:])
		n, err := s.p.transfer(o, s.abort, s.deadline, func(ov *syscall.Overlapped) error {
			var done uint32
			return syscall.WriteFile(s.p.h, o.buf[:size], &done, ov)
		})
		if sent += n; err != nil {
			return sent, err
		}
	}
	return sent, nil
}
