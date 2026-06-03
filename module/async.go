package async

/*
#include <stdlib.h>
#include <stdint.h>
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dunglas/frankenphp"
)

var (
	globalManager   *manager
	globalManagerMu sync.RWMutex
)

type manager struct {
	workers frankenphp.Workers
	maxWait time.Duration
	tasks   map[uint64]*task
	tasksMu sync.Mutex
	nextID  atomic.Uint64
	closed  atomic.Bool
}

type task struct {
	result chan result
	cancel context.CancelFunc
	done   atomic.Bool
}

type result struct {
	valueJSON string
	err       string
}

type workerEnvelope struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  string          `json:"error"`
}

func newManager(workers frankenphp.Workers, maxWait time.Duration) *manager {
	return &manager{
		workers: workers,
		maxWait: maxWait,
		tasks:   make(map[uint64]*task),
	}
}

func currentManager() *manager {
	globalManagerMu.RLock()
	m := globalManager
	globalManagerMu.RUnlock()
	return m
}

func (m *manager) close() {
	if m == nil {
		return
	}

	m.closed.Store(true)

	m.tasksMu.Lock()
	tasks := m.tasks
	m.tasks = make(map[uint64]*task)
	m.tasksMu.Unlock()

	for _, task := range tasks {
		task.cancelIfSet()
		task.finish(result{err: "async worker is shutting down"})
	}
}

func (m *manager) dispatch(className string, argsJSON string) (uint64, error) {
	if m == nil || m.closed.Load() || m.workers == nil {
		return 0, errors.New("async is not configured")
	}
	if className == "" {
		return 0, errors.New("async job class must not be empty")
	}
	if !json.Valid([]byte(argsJSON)) {
		return 0, errors.New("async job args must be JSON-compatible")
	}

	payloadJSON, err := buildPayloadJSON(className, argsJSON)
	if err != nil {
		return 0, err
	}

	id := m.nextHandle()
	ctx, cancel := context.WithTimeout(context.Background(), m.maxWait)
	task := &task{
		result: make(chan result, 1),
		cancel: cancel,
	}

	if err := m.store(id, task); err != nil {
		return 0, err
	}

	go m.run(ctx, task, payloadJSON)

	return id, nil
}

func buildPayloadJSON(className string, argsJSON string) (string, error) {
	classJSON, err := json.Marshal(className)
	if err != nil {
		return "", fmt.Errorf("failed to encode async job class: %w", err)
	}

	return fmt.Sprintf(`{"class":%s,"args":%s}`, classJSON, argsJSON), nil
}

func (m *manager) nextHandle() uint64 {
	for {
		id := m.nextID.Add(1)
		if id != 0 {
			return id
		}
	}
}

func (m *manager) store(id uint64, task *task) error {
	m.tasksMu.Lock()
	defer m.tasksMu.Unlock()

	if m.closed.Load() {
		task.cancelIfSet()
		return errors.New("async worker is shutting down")
	}

	m.tasks[id] = task
	return nil
}

func (m *manager) take(id uint64) (*task, bool) {
	if m == nil {
		return nil, false
	}

	m.tasksMu.Lock()
	task, ok := m.tasks[id]
	if ok {
		delete(m.tasks, id)
	}
	m.tasksMu.Unlock()

	return task, ok
}

func (m *manager) cancel(id uint64) {
	task, ok := m.take(id)
	if ok {
		task.cancelIfSet()
	}
}

func (m *manager) await(id uint64, timeout time.Duration) (string, error) {
	if m == nil {
		return "", errors.New("async is not configured")
	}

	task, ok := m.take(id)
	if !ok {
		return "", errors.New("unknown or already awaited async task")
	}

	return awaitResult(task, timeout)
}

func (m *manager) run(ctx context.Context, task *task, payload string) {
	defer task.cancelIfSet()

	response, err := m.workers.SendMessage(ctx, payload, nil)
	if err != nil {
		task.finish(result{err: err.Error()})
		return
	}

	envelope, err := normalizeWorkerResponse(response)
	if err != nil {
		task.finish(result{err: err.Error()})
		return
	}

	if !envelope.OK {
		if envelope.Error == "" {
			envelope.Error = "async worker returned an error"
		}
		task.finish(result{err: envelope.Error})
		return
	}

	if envelope.Result == nil {
		envelope.Result = json.RawMessage("null")
	}

	task.finish(result{valueJSON: string(envelope.Result)})
}

func awaitResult(task *task, timeout time.Duration) (string, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case result := <-task.result:
		if result.err != "" {
			return "", errors.New(result.err)
		}
		if !json.Valid([]byte(result.valueJSON)) {
			return "", errors.New("async worker returned a non-JSON-compatible result")
		}
		return result.valueJSON, nil
	case <-timer.C:
		task.cancelIfSet()
		return "", fmt.Errorf("async await timed out after %s", timeout)
	}
}

func (t *task) cancelIfSet() {
	if t.cancel != nil {
		t.cancel()
	}
}

func (t *task) finish(result result) {
	if !t.done.CompareAndSwap(false, true) {
		return
	}

	select {
	case t.result <- result:
	default:
	}
}

func normalizeWorkerResponse(response any) (workerEnvelope, error) {
	switch value := response.(type) {
	case string:
		return decodeEnvelope([]byte(value))
	case []byte:
		return decodeEnvelope(value)
	case map[string]any:
		data, err := json.Marshal(value)
		if err != nil {
			return workerEnvelope{}, fmt.Errorf("async worker returned a non-JSON-compatible response: %w", err)
		}
		return decodeEnvelope(data)
	case frankenphp.AssociativeArray[any]:
		data, err := json.Marshal(value.Map)
		if err != nil {
			return workerEnvelope{}, fmt.Errorf("async worker returned a non-JSON-compatible response: %w", err)
		}
		return decodeEnvelope(data)
	default:
		return workerEnvelope{}, fmt.Errorf("async worker returned unsupported response type %T", response)
	}
}

func decodeEnvelope(data []byte) (workerEnvelope, error) {
	var envelope workerEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return workerEnvelope{}, fmt.Errorf("async worker returned an invalid response envelope: %w", err)
	}
	return envelope, nil
}

//export go_async_dispatch
func go_async_dispatch(className *C.char, classNameLen C.size_t, argsJSON *C.char, argsJSONLen C.size_t, errOut **C.char) C.uint64_t {
	class := C.GoStringN(className, C.int(classNameLen))
	args := C.GoStringN(argsJSON, C.int(argsJSONLen))

	handle, err := currentManager().dispatch(class, args)
	if err != nil {
		*errOut = C.CString(err.Error())
		return 0
	}

	return C.uint64_t(handle)
}

//export go_async_await
func go_async_await(handle C.uint64_t, timeoutSeconds C.double, errOut **C.char) *C.char {
	if timeoutSeconds < 0 {
		*errOut = C.CString("async timeout must be greater than or equal to zero")
		return nil
	}

	result, err := currentManager().await(uint64(handle), time.Duration(float64(timeoutSeconds)*float64(time.Second)))
	if err != nil {
		*errOut = C.CString(err.Error())
		return nil
	}

	return C.CString(result)
}

//export go_async_cancel
func go_async_cancel(handle C.uint64_t) {
	m := currentManager()
	if m != nil {
		m.cancel(uint64(handle))
	}
}

//export go_async_workers
func go_async_workers() C.int {
	m := currentManager()
	if m == nil || m.workers == nil || m.closed.Load() {
		return 0
	}

	return C.int(m.workers.NumThreads())
}
