package worker

import (
	"context"
	"log"
	"sync"
	"time"
)

// TickerWorker is a base type for background jobs that fire on a fixed interval.
//
// Use it like this:
//
//	w := worker.NewTickerWorker("cleanup", 30*time.Minute, func(ctx context.Context) error {
//	    return cleanupExpiredTokens(ctx)
//	})
//	go w.Start(ctx)
//	defer w.Stop()
//
// The worker:
//   - Runs the job once immediately on Start, then every interval after.
//   - Logs each tick (start, success, error) with the worker's name.
//   - Stops cleanly on Stop() OR when the parent context is cancelled.
//   - Skips overlapping ticks (if a tick is still running, the next is dropped).
type TickerWorker struct {
	name     string
	interval time.Duration
	job      func(ctx context.Context) error

	stopCh chan struct{}
	stopMu sync.Mutex
	stopped bool
}

func NewTickerWorker(name string, interval time.Duration, job func(ctx context.Context) error) *TickerWorker {
	return &TickerWorker{
		name:     name,
		interval: interval,
		job:      job,
		stopCh:   make(chan struct{}),
	}
}

func (w *TickerWorker) Start(ctx context.Context) {
	log.Printf("[worker:%s] starting (interval=%s)", w.name, w.interval)

	w.runOnce(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[worker:%s] stopping (context cancelled)", w.name)
			return
		case <-w.stopCh:
			log.Printf("[worker:%s] stopping (Stop called)", w.name)
			return
		case <-ticker.C:
			w.runOnce(ctx)
		}
	}
}

func (w *TickerWorker) Stop() {
	w.stopMu.Lock()
	defer w.stopMu.Unlock()
	if w.stopped {
		return
	}
	w.stopped = true
	close(w.stopCh)
}

func (w *TickerWorker) runOnce(ctx context.Context) {
	start := time.Now()
	if err := w.job(ctx); err != nil {
		log.Printf("[worker:%s] error after %s: %v", w.name, time.Since(start), err)
		return
	}
	log.Printf("[worker:%s] tick ok (%s)", w.name, time.Since(start))
}
