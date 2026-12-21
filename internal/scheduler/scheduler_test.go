package scheduler

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestSchedulerRunsAndStops(t *testing.T) {
	var runs atomic.Int32
	ran := make(chan struct{}, 4)
	scheduler := New(func(ctx context.Context) error {
		runs.Add(1)
		select {
		case ran <- struct{}{}:
		default:
		}
		return nil
	})
	scheduler.Start(context.Background(), 20*time.Millisecond)
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not run")
	}
	last, next := scheduler.Status()
	if last == nil || next == nil {
		t.Fatalf("status last=%v next=%v", last, next)
	}
	scheduler.Stop(2 * time.Second)
	count := runs.Load()
	time.Sleep(80 * time.Millisecond)
	if runs.Load() != count {
		t.Errorf("scheduler still running after Stop: %d -> %d", count, runs.Load())
	}
	if _, next := scheduler.Status(); next != nil {
		t.Errorf("next should be nil after Stop, got %v", next)
	}
}

func TestSchedulerSkipsOverlap(t *testing.T) {
	block := make(chan struct{})
	started := make(chan struct{}, 1)
	var runs atomic.Int32
	scheduler := New(func(ctx context.Context) error {
		runs.Add(1)
		select {
		case started <- struct{}{}:
		default:
		}
		<-block
		return nil
	})
	scheduler.Trigger()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("trigger did not start")
	}
	scheduler.Trigger()
	time.Sleep(50 * time.Millisecond)
	if runs.Load() != 1 {
		t.Errorf("overlapping run happened: runs=%d", runs.Load())
	}
	close(block)
}
