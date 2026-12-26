package main

import (
	"context"
	"flag"
	"fmt"

	service "echoink/internal/app"
	"echoink/internal/core"
	"echoink/internal/ipc"
)

// engine açık uygulamanın ve bu sürecin ortak yaptığı işlerdir.
type engine interface {
	CheckSTT(ctx context.Context, req service.STTRequest) error
	Transcribe(ctx context.Context, req service.STTRequest) (*service.STTResult, error)
	Speak(ctx context.Context, req service.TTSRequest) (*service.TTSResult, error)
}

func localFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("local", false, "açık Echoink uygulamasına iletme, işi bu komutta çalıştır")
}

// forwarder işleri açık uygulamaya yaptırır, uygulama yoksa bu süreçte çalıştırır.
type forwarder struct {
	a      *app
	local  *service.App
	remote *ipc.Client // nil ise iş bu süreçte çalışır
}

func (a *app) forwarder(s *service.App, local bool) *forwarder {
	f := &forwarder{a: a, local: s}
	if local {
		fmt.Fprintln(a.err, "İş bu komutta çalışıyor (--local).")
		return f
	}
	c, err := ipc.NewClient(s.Home())
	if err != nil {
		fmt.Fprintf(a.err, "Uyarı: %v; iş bu komutta çalışıyor.\n", err)
		return f
	}
	told := false
	c.Connected = func() {
		if !told {
			told = true
			fmt.Fprintln(a.err, "Açık Echoink uygulaması kullanılıyor.")
		}
	}
	f.remote = c
	return f
}

// do fn'i uygulamayla, iş ona hiç gitmediyse bu süreçte çalıştırır. Gönderilmiş
// iş yeniden çalıştırılmaz.
func (f *forwarder) do(fn func(engine) error) error {
	if f.remote != nil {
		err := fn(f.remote)
		if !ipc.NotSent(err) {
			return err
		}
		if core.CodeOf(err) == ipc.CodeNotRunning {
			fmt.Fprintln(f.a.err, "Echoink uygulaması açık değil; iş bu komutta çalışıyor.")
		} else {
			fmt.Fprintf(f.a.err, "Uyarı: %v; iş bu komutta çalışıyor.\n", err)
		}
		f.remote = nil
	}
	return fn(f.local)
}
