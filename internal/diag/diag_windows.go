// Package diag çalışılan bilgisayarın gerçek ortam bilgisini toplar.
package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"echoink/internal/core"
)

// System alınamayan değerleri "N/A" olarak taşır.
type System struct {
	Windows    string      `json:"windows"`
	Arch       string      `json:"arch"`
	CPU        string      `json:"cpu"`
	Threads    int         `json:"logical_processors"`
	RAMTotalMB core.Metric `json:"ram_total_mb"`
	RAMFreeMB  core.Metric `json:"ram_free_mb"`
	GPUs       []string    `json:"gpus"` // boşsa ekran kartı bulunamadı
	DiskPath   string      `json:"disk_path"`
	DiskFreeMB core.Metric `json:"disk_free_mb"`
}

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procRtlGetVersion        = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlGetVersion")
	procEnumDisplayDevices   = syscall.NewLazyDLL("user32.dll").NewProc("EnumDisplayDevicesW")
)

const mib = 1 << 20

// Collect ortam bilgisini toplar; boş disk, home klasörünün bulunduğu sürücü içindir.
func Collect(home string) System {
	s := System{
		Windows: windowsVersion(),
		Arch:    runtime.GOARCH,
		CPU: orNA(registryString(syscall.HKEY_LOCAL_MACHINE,
			`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")),
		Threads: runtime.NumCPU(),
		GPUs:    gpus(),
	}
	s.RAMTotalMB, s.RAMFreeMB = memory()
	s.DiskPath, s.DiskFreeMB = freeDisk(home)
	return s
}

func orNA(s string) string {
	if s = strings.TrimSpace(s); s == "" {
		return core.NotAvailable
	}
	return s
}

func windowsVersion() string {
	var v struct {
		size, major, minor, build, platform uint32
		servicePack                         [128]uint16
	}
	v.size = uint32(unsafe.Sizeof(v))
	if status, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v))); status != 0 {
		return core.NotAvailable
	}
	name := fmt.Sprintf("Windows %d.%d", v.major, v.minor)
	if v.major == 10 { // Windows 11 de çekirdek sürümünü 10.0 bildirir
		name = "Windows 10"
		if v.build >= 22000 {
			name = "Windows 11"
		}
	}
	const key = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	for _, value := range []string{"DisplayVersion", "EditionID"} {
		if s := registryString(syscall.HKEY_LOCAL_MACHINE, key, value); s != "" {
			name += " " + s
		}
	}
	return fmt.Sprintf("%s (derleme %d)", name, v.build)
}

func registryString(root syscall.Handle, path, name string) string {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return ""
	}
	var key syscall.Handle
	if syscall.RegOpenKeyEx(root, p, 0, syscall.KEY_READ, &key) != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)
	var buf [512]uint16
	size, typ := uint32(unsafe.Sizeof(buf)), uint32(0)
	err = syscall.RegQueryValueEx(key, n, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size)
	if err != nil || typ != syscall.REG_SZ {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}

func memory() (total, free core.Metric) {
	var m struct {
		size, load                                     uint32
		totalPhys, freePhys, totalPage, freePage       uint64
		totalVirtual, freeVirtual, freeExtendedVirtual uint64
	}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return core.Unavailable(), core.Unavailable()
	}
	return core.Measured(float64(m.totalPhys / mib)), core.Measured(float64(m.freePhys / mib))
}

func gpus() []string {
	list := []string{}
	for i := uintptr(0); ; i++ {
		var d struct {
			size        uint32
			name        [32]uint16
			description [128]uint16
			flags       uint32
			id, key     [128]uint16
		}
		d.size = uint32(unsafe.Sizeof(d))
		if ok, _, _ := procEnumDisplayDevices.Call(0, i, uintptr(unsafe.Pointer(&d)), 0); ok == 0 {
			return list
		}
		// Her ekran çıkışı ayrı satırdır; aynı kart bir kez yazılır.
		if s := strings.TrimSpace(syscall.UTF16ToString(d.description[:])); s != "" && !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
}

// freeDisk klasör henüz yoksa var olan en yakın üst klasörü ölçer.
func freeDisk(dir string) (string, core.Metric) {
	for {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir, core.Unavailable()
		}
		dir = parent
	}
	free, err := core.FreeDisk(dir)
	if err != nil {
		return dir, core.Unavailable()
	}
	return dir, core.Measured(float64(free / mib))
}
