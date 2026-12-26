package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// Status bir işin durumudur.
type Status string

const (
	StatusQueued   Status = "queued"
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusFailed   Status = "failed"
	StatusTimeout  Status = "timeout"
	StatusCanceled Status = "canceled"
)

// JobInfo bir işin belli bir andaki görüntüsüdür.
type JobInfo struct {
	ID       string
	Name     string
	Status   Status
	Queued   time.Time
	Started  time.Time // kuyrukta iptal edilen işte sıfırdır
	Finished time.Time
	Err      error
}

// Duration işin çalışma süresidir; kuyrukta beklenen süreyi içermez.
func (i JobInfo) Duration() time.Duration {
	switch {
	case i.Started.IsZero():
		return 0
	case i.Finished.IsZero():
		return time.Since(i.Started)
	}
	return i.Finished.Sub(i.Started)
}

// Job kuyruğa alınmış bir iştir.
type Job struct {
	mu     sync.Mutex
	info   JobInfo
	cancel context.CancelFunc
	done   chan struct{}
}

func (j *Job) Info() JobInfo {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.info
}

// Cancel işi iptal eder; kuyrukta bekleyen iş hiç çalışmaz.
func (j *Job) Cancel() { j.cancel() }

// Wait iş bitene kadar bekler ve işin hatasını döndürür.
func (j *Job) Wait() error {
	<-j.done
	return j.Info().Err
}

func (j *Job) finish(err error) {
	j.mu.Lock()
	j.info.Finished = time.Now()
	j.info.Err = err
	switch KindOf(err) {
	case "":
		j.info.Status = StatusDone
	case KindTimeout:
		j.info.Status = StatusTimeout
	case KindCanceled:
		j.info.Status = StatusCanceled
	default:
		j.info.Status = StatusFailed
	}
	j.mu.Unlock()
	close(j.done)
}

// Queue işleri veriliş sırasıyla ve teker teker çalıştırır. Aynı motorda iki
// ağır işin aynı anda çalışmasını önler. Sıfır değeri kullanıma hazırdır.
type Queue struct {
	mu     sync.Mutex
	tail   chan struct{} // son işin sırayı bıraktığı an kapanır
	closed bool
	jobs   sync.WaitGroup
	cancel map[*Job]context.CancelFunc // yalnız bitmemiş işler
}

// Submit işi sıraya koyar. Zaman aşımı iş çalışmaya başlayınca işler; 0 sınırsızdır.
func (q *Queue) Submit(ctx context.Context, name string, timeout time.Duration, fn func(context.Context) error) (*Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return nil, Errorf(KindInternal, "iş kuyruğu kapalı")
	}
	ctx, cancel := context.WithCancel(ctx)
	j := &Job{
		info:   JobInfo{ID: NewID(), Name: name, Status: StatusQueued, Queued: time.Now()},
		cancel: cancel,
		done:   make(chan struct{}),
	}
	prev, turn := q.tail, make(chan struct{})
	q.tail = turn
	if q.cancel == nil {
		q.cancel = map[*Job]context.CancelFunc{}
	}
	q.cancel[j] = cancel
	q.jobs.Add(1)
	go func() {
		defer q.jobs.Done()
		defer func() {
			q.mu.Lock()
			delete(q.cancel, j)
			q.mu.Unlock()
		}()
		defer close(turn)
		defer cancel()
		if prev != nil {
			select {
			case <-prev:
			case <-ctx.Done():
				j.finish(ContextError(ctx))
				<-prev // sonraki iş, çalışan işin önüne geçmesin
				return
			}
		}
		if ctx.Err() != nil {
			j.finish(ContextError(ctx))
			return
		}
		j.mu.Lock()
		j.info.Status, j.info.Started = StatusRunning, time.Now()
		j.mu.Unlock()
		runCtx := ctx
		if timeout > 0 {
			var stop context.CancelFunc
			runCtx, stop = context.WithTimeout(ctx, timeout)
			defer stop()
		}
		j.finish(fn(runCtx))
	}()
	return j, nil
}

// Close bekleyen ve çalışan işleri iptal eder, hepsinin bitmesini bekler.
func (q *Queue) Close() {
	q.mu.Lock()
	q.closed = true
	for _, c := range q.cancel {
		c()
	}
	q.cancel = nil
	q.mu.Unlock()
	q.jobs.Wait()
}

// NewID zamana göre sıralanabilen, dosya adında kullanılabilen bir kimlik üretir.
func NewID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return time.Now().UTC().Format("20060102T150405.000") + "-" + hex.EncodeToString(b[:])
}
