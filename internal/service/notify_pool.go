package service

import (
	"runtime/debug"
	"sync"

	"ITAssetPro/internal/pkg/logger"
)

const notifyQueueCapacity = 256

type notifyPoolState uint8

const (
	notifyPoolAccepting notifyPoolState = iota
	notifyPoolClosing
	notifyPoolClosed
)

type notifyTaskTracker struct {
	mu     sync.Mutex
	cond   *sync.Cond
	active int
}

func newNotifyTaskTracker() *notifyTaskTracker {
	tracker := &notifyTaskTracker{}
	tracker.cond = sync.NewCond(&tracker.mu)
	return tracker
}

func (t *notifyTaskTracker) add() {
	t.mu.Lock()
	t.active++
	t.mu.Unlock()
}

func (t *notifyTaskTracker) done() {
	t.mu.Lock()
	t.active--
	if t.active == 0 {
		t.cond.Broadcast()
	}
	t.mu.Unlock()
}

func (t *notifyTaskTracker) wait() {
	t.mu.Lock()
	for t.active > 0 {
		t.cond.Wait()
	}
	t.mu.Unlock()
}

type notifyPool struct {
	mu           sync.RWMutex
	stateChanged *sync.Cond
	state        notifyPoolState
	queue        chan func()
	workers      *sync.WaitGroup
	tasks        *notifyTaskTracker
}

func newNotifyPool() *notifyPool {
	pool := &notifyPool{
		state: notifyPoolAccepting,
		tasks: newNotifyTaskTracker(),
	}
	pool.stateChanged = sync.NewCond(&pool.mu)
	return pool
}

func (p *notifyPool) init(workers int) {
	if workers <= 0 {
		workers = 4
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	for p.state == notifyPoolClosing {
		p.stateChanged.Wait()
	}
	if p.queue != nil {
		return
	}
	p.state = notifyPoolAccepting

	queue := make(chan func(), notifyQueueCapacity)
	workerGroup := &sync.WaitGroup{}
	p.queue = queue
	p.workers = workerGroup
	for i := 0; i < workers; i++ {
		workerGroup.Add(1)
		go func() {
			defer workerGroup.Done()
			for fn := range queue {
				fn()
			}
		}()
	}
}

func (p *notifyPool) enqueue(fn func()) {
	if fn == nil {
		return
	}

	p.mu.Lock()
	if p.state != notifyPoolAccepting {
		p.mu.Unlock()
		return
	}
	p.tasks.add()
	tracked := func() {
		defer func() {
			recovered := recover()
			p.tasks.done()
			if recovered != nil {
				logger.Error(
					"notification task panicked",
					"panic", recovered,
					"stack", string(debug.Stack()),
				)
			}
		}()
		fn()
	}

	queue := p.queue
	if queue != nil {
		select {
		case queue <- tracked:
			p.mu.Unlock()
			return
		default:
		}
	}
	p.mu.Unlock()

	// The pool may be uninitialized or saturated. The fallback goroutine remains
	// tracked so shutdown and tests can still wait until it has released resources.
	go tracked()
}

func (p *notifyPool) wait() {
	p.tasks.wait()
}

func (p *notifyPool) shutdown() {
	p.mu.Lock()
	for p.state == notifyPoolClosing {
		p.stateChanged.Wait()
	}
	if p.state == notifyPoolClosed {
		p.mu.Unlock()
		return
	}
	p.state = notifyPoolClosing

	queue := p.queue
	workers := p.workers
	if queue != nil {
		p.queue = nil
		p.workers = nil
		close(queue)
	}
	p.mu.Unlock()

	if workers != nil {
		workers.Wait()
	}
	p.wait()

	p.mu.Lock()
	p.state = notifyPoolClosed
	p.stateChanged.Broadcast()
	p.mu.Unlock()
}

var defaultNotifyPool = newNotifyPool()

// InitNotifyPool 初始化通知 worker pool。
func InitNotifyPool(workers int) {
	defaultNotifyPool.init(workers)
}

// EnqueueNotify 将异步任务提交到 worker pool。
// 如果 pool 未初始化或队列已满，降级为直接启动 goroutine；
// ShutdownNotifyPool 开始后拒绝新任务，直到显式重新初始化。
func EnqueueNotify(fn func()) {
	defaultNotifyPool.enqueue(fn)
}

// WaitNotifyIdle waits until every submitted notification task has returned.
// It does not close the shared queue, so it is safe to use from test cleanup.
func WaitNotifyIdle() {
	defaultNotifyPool.wait()
}

// ShutdownNotifyPool stops accepting submissions, then waits for every task
// accepted before that barrier. A later InitNotifyPool call starts a fresh pool.
func ShutdownNotifyPool() {
	defaultNotifyPool.shutdown()
}
