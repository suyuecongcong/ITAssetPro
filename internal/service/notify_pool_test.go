package service

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestShutdownNotifyPoolWaitsForFallbackTasks(t *testing.T) {
	pool := newNotifyPool()
	var once sync.Once
	started := make(chan struct{})
	release := make(chan struct{})
	pool.enqueue(func() {
		once.Do(func() { close(started) })
		<-release
	})

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("fallback notification task did not start")
	}

	shutdownDone := make(chan struct{})
	go func() {
		pool.shutdown()
		close(shutdownDone)
	}()

	select {
	case <-shutdownDone:
		close(release)
		t.Fatal("shutdown returned while a fallback notification task was still running")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	select {
	case <-shutdownDone:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown did not return after the fallback notification task completed")
	}
}

func TestNotifyPoolWaitTracksQueuedAndOverflowTasksConcurrently(t *testing.T) {
	pool := newNotifyPool()
	pool.init(1)
	t.Cleanup(pool.shutdown)

	release := make(chan struct{})
	workerStarted := make(chan struct{})
	pool.enqueue(func() {
		close(workerStarted)
		<-release
	})
	select {
	case <-workerStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("notification worker did not start")
	}

	for i := 0; i < notifyQueueCapacity; i++ {
		pool.enqueue(func() { <-release })
	}
	overflowStarted := make(chan struct{})
	pool.enqueue(func() {
		close(overflowStarted)
		<-release
	})
	select {
	case <-overflowStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("overflow fallback task did not start")
	}

	waitDone := make(chan struct{})
	go func() {
		pool.wait()
		close(waitDone)
	}()
	select {
	case <-waitDone:
		close(release)
		t.Fatal("wait returned while queued and overflow tasks were still active")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	select {
	case <-waitDone:
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not observe all queued and overflow tasks completing")
	}
}

func TestNotifyPoolRejectsAfterShutdownUntilExplicitRestart(t *testing.T) {
	pool := newNotifyPool()
	pool.init(1)
	pool.shutdown()

	var calls atomic.Int64
	pool.enqueue(func() { calls.Add(1) })
	pool.wait()
	if got := calls.Load(); got != 0 {
		t.Errorf("task submitted after shutdown ran %d times, want 0", got)
	}

	pool.init(1)
	pool.enqueue(func() { calls.Add(1) })
	pool.wait()
	if got := calls.Load(); got != 1 {
		t.Errorf("task count after explicit restart = %d, want 1", got)
	}
	pool.shutdown()
}

func TestNotifyPoolRejectsEnqueueRacingWithShutdown(t *testing.T) {
	for iteration := 0; iteration < 100; iteration++ {
		pool := newNotifyPool()
		pool.init(1)

		started := make(chan struct{})
		release := make(chan struct{})
		pool.enqueue(func() {
			close(started)
			<-release
		})
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("iteration %d: worker did not start", iteration)
		}

		shutdownDone := make(chan struct{})
		go func() {
			pool.shutdown()
			close(shutdownDone)
		}()

		deadline := time.Now().Add(2 * time.Second)
		for {
			pool.mu.RLock()
			queueDetached := pool.queue == nil
			pool.mu.RUnlock()
			if queueDetached {
				break
			}
			if time.Now().After(deadline) {
				close(release)
				t.Fatalf("iteration %d: shutdown did not close submissions", iteration)
			}
			time.Sleep(time.Millisecond)
		}

		var lateStarts atomic.Int64
		pool.enqueue(func() { lateStarts.Add(1) })
		close(release)
		select {
		case <-shutdownDone:
		case <-time.After(2 * time.Second):
			t.Fatalf("iteration %d: shutdown did not return", iteration)
		}
		if got := lateStarts.Load(); got != 0 {
			t.Fatalf("iteration %d: %d tasks started after shutdown stopped accepting", iteration, got)
		}
	}
}

func TestNotifyPoolRecoversFallbackTaskPanicAndDrains(t *testing.T) {
	pool := newNotifyPool()
	pool.enqueue(func() { panic("fallback boom") })
	pool.wait()

	done := make(chan struct{})
	pool.enqueue(func() { close(done) })
	pool.wait()
	select {
	case <-done:
	default:
		t.Fatal("pool did not remain usable after fallback task panic")
	}
	pool.shutdown()
}

func TestNotifyPoolRecoversQueuedTaskPanicAndKeepsWorkerAlive(t *testing.T) {
	pool := newNotifyPool()
	pool.init(1)
	pool.enqueue(func() { panic("queued boom") })

	done := make(chan struct{})
	pool.enqueue(func() { close(done) })
	pool.wait()
	select {
	case <-done:
	default:
		t.Fatal("worker did not process tasks after a queued task panic")
	}
	pool.shutdown()
}
