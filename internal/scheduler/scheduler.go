package scheduler

import (
	"context"
	"sync"
	"time"
)

type Scheduler struct {
	collect func(context.Context) error

	mu      sync.Mutex
	ctx     context.Context
	cancel  context.CancelFunc
	done    chan struct{}
	lastRun *time.Time
	nextRun *time.Time
	running bool
}

func New(collect func(context.Context) error) *Scheduler {
	return &Scheduler{collect: collect}
}

func (s *Scheduler) Start(parent context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Hour
	}
	s.Stop(2 * time.Second)
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	next := time.Now().Add(interval)
	s.mu.Lock()
	s.ctx = ctx
	s.cancel = cancel
	s.done = done
	s.nextRun = &next
	s.mu.Unlock()
	go s.loop(ctx, done, interval)
}

func (s *Scheduler) loop(ctx context.Context, done chan struct{}, interval time.Duration) {
	defer close(done)
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		s.run(ctx)
		next := time.Now().Add(interval)
		s.mu.Lock()
		s.nextRun = &next
		s.mu.Unlock()
		timer.Reset(interval)
	}
}

func (s *Scheduler) run(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	now := time.Now()
	s.lastRun = &now
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()
	if s.collect != nil {
		_ = s.collect(ctx)
	}
}

// Trigger starts a collection pass without blocking the caller.
func (s *Scheduler) Trigger() {
	s.mu.Lock()
	ctx := s.ctx
	s.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	go s.run(ctx)
}

func (s *Scheduler) Stop(timeout time.Duration) {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.cancel = nil
	s.nextRun = nil
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	if done != nil {
		select {
		case <-done:
		case <-time.After(timeout):
		}
	}
}

func (s *Scheduler) Status() (last, next *time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastRun != nil {
		value := *s.lastRun
		last = &value
	}
	if s.nextRun != nil {
		value := *s.nextRun
		next = &value
	}
	return last, next
}
