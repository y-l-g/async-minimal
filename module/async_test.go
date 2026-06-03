package async

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

type fakeWorkers struct {
	delay    time.Duration
	response any
	err      error
	threads  int
	calls    atomic.Int64
	canceled chan struct{}
}

func (f *fakeWorkers) SendRequest(http.ResponseWriter, *http.Request) error {
	return nil
}

func (f *fakeWorkers) SendMessage(ctx context.Context, message any, _ http.ResponseWriter) (any, error) {
	f.calls.Add(1)

	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			if f.canceled != nil {
				close(f.canceled)
			}
			return nil, ctx.Err()
		}
	}

	if f.err != nil {
		return nil, f.err
	}

	return f.response, nil
}

func (f *fakeWorkers) NumThreads() int {
	return f.threads
}

func TestDispatchAndAwait(t *testing.T) {
	m := newManager(&fakeWorkers{response: `{"ok":true,"result":{"answer":42}}`, threads: 3}, time.Second)

	handle, err := m.dispatch("App\\Job", `{"name":"demo"}`)
	if err != nil {
		t.Fatalf("dispatch failed: %v", err)
	}

	result, err := m.await(handle, time.Second)
	if err != nil {
		t.Fatalf("await failed: %v", err)
	}

	if result != `{"answer":42}` {
		t.Fatalf("unexpected result: %s", result)
	}
}

func TestWorkerErrorPropagates(t *testing.T) {
	m := newManager(&fakeWorkers{response: `{"ok":false,"error":"job failed"}`}, time.Second)

	handle, err := m.dispatch("App\\Job", `[]`)
	if err != nil {
		t.Fatalf("dispatch failed: %v", err)
	}

	if _, err := m.await(handle, time.Second); err == nil || err.Error() != "job failed" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAwaitTimeoutCancelsWorker(t *testing.T) {
	canceled := make(chan struct{})
	m := newManager(&fakeWorkers{
		delay:    time.Second,
		response: `{"ok":true,"result":"late"}`,
		canceled: canceled,
	}, time.Second)

	handle, err := m.dispatch("App\\SlowJob", `[]`)
	if err != nil {
		t.Fatalf("dispatch failed: %v", err)
	}

	if _, err := m.await(handle, time.Millisecond); err == nil {
		t.Fatal("expected timeout")
	}

	select {
	case <-canceled:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("worker context was not canceled")
	}
}

func TestAwaitSameHandleTwiceFails(t *testing.T) {
	m := newManager(&fakeWorkers{response: `{"ok":true,"result":123}`}, time.Second)

	handle, err := m.dispatch("App\\Job", `[]`)
	if err != nil {
		t.Fatalf("dispatch failed: %v", err)
	}

	if _, err := m.await(handle, time.Second); err != nil {
		t.Fatalf("first await failed: %v", err)
	}

	if _, err := m.await(handle, time.Second); err == nil {
		t.Fatal("expected second await to fail")
	}
}

func TestSendMessageErrorPropagates(t *testing.T) {
	m := newManager(&fakeWorkers{err: errors.New("send failed")}, time.Second)

	handle, err := m.dispatch("App\\Job", `[]`)
	if err != nil {
		t.Fatalf("dispatch failed: %v", err)
	}

	if _, err := m.await(handle, time.Second); err == nil || err.Error() != "send failed" {
		t.Fatalf("unexpected error: %v", err)
	}
}
