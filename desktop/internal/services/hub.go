package services

import (
	"context"
	"sync"
	"time"

	"github.com/aera-app/aera/desktop/internal/runner"
)

// EventEmitter abstracts Wails runtime.EventsEmit so services stay unit-testable.
type EventEmitter func(eventName string, optionalData ...any)

// Hub coordinates live event emission, internal listeners, log ring-buffer history, and task cancellation.
type Hub struct {
	mu        sync.Mutex
	emit      EventEmitter
	listeners map[int]EventEmitter
	nextSubID int
	logs      []runner.LogEntry
	maxLogs   int
	tasks     map[string]context.CancelFunc
}

func NewHub(emit EventEmitter) *Hub {
	return &Hub{
		emit:      emit,
		listeners: make(map[int]EventEmitter),
		logs:      make([]runner.LogEntry, 0, 256),
		maxLogs:   300,
		tasks:     make(map[string]context.CancelFunc),
	}
}

func (h *Hub) SetEmitter(emit EventEmitter) {
	h.mu.Lock()
	h.emit = emit
	h.mu.Unlock()
}

// AddListener registers a temporary internal event subscriber and returns an unsubscribe closure.
func (h *Hub) AddListener(fn EventEmitter) func() {
	h.mu.Lock()
	h.nextSubID++
	id := h.nextSubID
	h.listeners[id] = fn
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		delete(h.listeners, id)
		h.mu.Unlock()
	}
}

func (h *Hub) Emit(eventName string, data ...any) {
	h.mu.Lock()
	fn := h.emit
	subs := make([]EventEmitter, 0, len(h.listeners))
	for _, s := range h.listeners {
		subs = append(subs, s)
	}
	h.mu.Unlock()
	if fn != nil {
		fn(eventName, data...)
	}
	for _, s := range subs {
		s(eventName, data...)
	}
}

func (h *Hub) Log(module, level, msg string) {
	h.AppendLog(runner.LogEntry{
		Timestamp: time.Now().Format("15:04:05"),
		Module:    module,
		Level:     level,
		Message:   msg,
	})
}

func (h *Hub) AppendLog(entry runner.LogEntry) {
	h.mu.Lock()
	if len(h.logs) >= h.maxLogs {
		copy(h.logs, h.logs[len(h.logs)-h.maxLogs+1:])
		h.logs = h.logs[:h.maxLogs-1]
	}
	h.logs = append(h.logs, entry)
	fn := h.emit
	h.mu.Unlock()

	if fn != nil {
		fn("aera:log", entry)
	}
}

func (h *Hub) RecentLogs() []runner.LogEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]runner.LogEntry, len(h.logs))
	copy(out, h.logs)
	return out
}

func (h *Hub) ClearLogs() {
	h.mu.Lock()
	h.logs = h.logs[:0]
	h.mu.Unlock()
	h.Emit("aera:logs:cleared")
}

// StartTask registers a cancellable context under key, cancelling any existing run for that key.
func (h *Hub) StartTask(parent context.Context, key string) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	h.mu.Lock()
	if prev, ok := h.tasks[key]; ok {
		prev()
	}
	h.tasks[key] = cancel
	h.mu.Unlock()
	return ctx, func() {
		cancel()
		h.mu.Lock()
		// Clear only if still current.
		delete(h.tasks, key)
		h.mu.Unlock()
	}
}

// CancelTask aborts an active task for the given module key.
func (h *Hub) CancelTask(key string) bool {
	h.mu.Lock()
	cancel, ok := h.tasks[key]
	if ok {
		delete(h.tasks, key)
	}
	h.mu.Unlock()
	if ok {
		cancel()
		h.Log(key, "warn", "任务已由用户取消")
	}
	return ok
}

// CancelAll terminates every active task (called on app shutdown).
func (h *Hub) CancelAll() {
	h.mu.Lock()
	all := make([]context.CancelFunc, 0, len(h.tasks))
	for k, fn := range h.tasks {
		all = append(all, fn)
		delete(h.tasks, k)
	}
	h.mu.Unlock()
	for _, fn := range all {
		fn()
	}
}
