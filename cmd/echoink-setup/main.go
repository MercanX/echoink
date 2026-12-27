// Command echoink-setup Echoink'i teknik olmayan kullanıcı için kuran tek dosyalık
// programdır. Kurulumu kendisi yapmaz: içindeki paketi geçici klasöre açar ve
// paketin install.ps1 betiğini çalıştırır.
//
// Deneme için: -dir <tam yol>, -no-shortcut ve pencere açmadan yalnız yazıya
// çevirmeyi kuran -quiet.
package main

import (
	"context"
	"flag"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"echoink/internal/core"
)

func main() { os.Exit(start()) }

func start() int {
	flags := flag.NewFlagSet("echoink-setup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", "", "")
	noShortcut := flags.Bool("no-shortcut", false, "")
	quiet := flags.Bool("quiet", false, "")
	t := texts[language()]
	if err := flags.Parse(os.Args[1:]); err != nil || flags.NArg() > 0 || *dir != "" && !filepath.IsAbs(*dir) {
		messageBox(0, t["title"], "echoink-setup [-dir C:\\...] [-no-shortcut] [-quiet]", 0x30)
		return 2
	}
	o := options{dir: *dir, dictation: true, noShortcut: *noShortcut}
	if o.dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			messageBox(0, t["title"], t["fail.unknown"], 0x10)
			return 1
		}
		o.dir = filepath.Join(cache, "Programs", "Echoink")
	}

	name := utf16ptr(`Local\EchoinkSetup`)
	mutex, _, err := procCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if err == syscall.ERROR_ALREADY_EXISTS {
		if !*quiet {
			messageBox(0, t["title"], t["twice"], 0x40)
		}
		return 1
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))

	// PowerShell 7'den açılırsa onun modül yolu PowerShell 5.1'i bozar.
	_ = os.Unsetenv("PSModulePath")
	in := &installer{payload: payload, shell: system(`WindowsPowerShell\v1.0\powershell.exe`), log: io.Discard, free: core.FreeDisk}
	logPath := filepath.Join(os.TempDir(), "echoink-setup.log")
	if f, err := os.Create(logPath); err == nil { // günlük açılamazsa kurulum yine çalışır
		defer f.Close()
		_, _ = f.WriteString("\ufeff")
		in.log = f
	}
	if *quiet {
		if in.run(context.Background(), o, func(step) {}) != "" {
			return 1
		}
		return 0
	}
	if err := runWindow(newSetup(in, o, t, logPath)); err != nil {
		messageBox(0, t["title"], t["fail.unknown"]+"\n\n"+err.Error(), 0x10)
		return 1
	}
	return 0
}
