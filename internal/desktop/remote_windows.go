package desktop

import (
	"context"

	"echoink/internal/app"
	"echoink/internal/core"
	"echoink/internal/ipc"
)

// remote CLI'dan gelen işleri servise iletir. Metin ve ilerleme yalnız isteyen
// komuta döner; pencereye, panoya, başka uygulamaya veya günlüğe verilmez.
//
// Yazıya çevirme, pencerenin sırasından geçer: App kendi kuyruğunda beklendiğini
// bildirmediği için pencere aksi halde beklerken "yazıya çevriliyor" derdi.
// Seslendirmede App sırayı kendisi bildirir.
type remote struct {
	ipc.Service
	line *core.Queue
}

func (r remote) Transcribe(ctx context.Context, req app.STTRequest) (*app.STTResult, error) {
	return transcribeInLine(ctx, r.line, func(ctx context.Context) (*app.STTResult, error) {
		return r.Service.Transcribe(ctx, req)
	})
}

// transcribeInLine fn'i sırası gelince çalıştırır. Beklerken iptal edilirse fn
// hiç çalışmaz ve süren işe dokunulmaz.
func transcribeInLine(ctx context.Context, line *core.Queue, fn func(context.Context) (*app.STTResult, error)) (*app.STTResult, error) {
	var res *app.STTResult
	job, err := line.Submit(ctx, "stt", 0, func(ctx context.Context) (err error) {
		res, err = fn(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := job.Wait(); err != nil {
		return nil, err
	}
	return res, nil
}

// startServer CLI'nın bu uygulamaya iş iletebilmesini sağlar. Açılamazsa uyarır;
// uygulama iletmesiz çalışmayı sürdürür.
func (u *ui) startServer(service ipc.Service) {
	srv, err := ipc.Serve(u.app.Home(), remote{service, &u.dict.line})
	if err == nil {
		u.srv = srv
		return
	}
	before, msg := getText(u.ctl[idStatus]), u.t("status.no_cli")
	u.notice(msg)
	if before != "" && before != u.t("status.ready") { // ör. kısayol uyarısı kaybolmasın
		u.status(before + "\n" + msg)
	}
}
