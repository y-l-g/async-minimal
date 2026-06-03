package async

import (
	"testing"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
)

func parseAsyncConfig(t *testing.T, input string) (*Async, error) {
	t.Helper()

	d := caddyfile.NewTestDispenser(input)
	a := &Async{}
	err := a.UnmarshalCaddyfile(d)
	return a, err
}

func TestUnmarshalAsyncConfig(t *testing.T) {
	a, err := parseAsyncConfig(t, `async {
		worker worker.php
		num_threads 4
		max_wait 10s
	}`)
	if err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	if a.Worker != "worker.php" || a.NumThreads != 4 {
		t.Fatalf("unexpected config: %#v", a)
	}
}

func TestProvisionRequiresWorker(t *testing.T) {
	if err := (&Async{}).Provision(caddy.Context{}); err == nil {
		t.Fatal("expected missing worker error")
	}
}
