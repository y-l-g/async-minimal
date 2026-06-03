package async

import (
	"fmt"
	"strconv"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/caddyconfig/httpcaddyfile"
	frankenphpCaddy "github.com/dunglas/frankenphp/caddy"
)

func init() {
	caddy.RegisterModule(Async{})
	httpcaddyfile.RegisterGlobalOption("async", parseGlobalOption)
}

type Async struct {
	Worker     string         `json:"worker,omitempty"`
	NumThreads int            `json:"num_threads,omitempty"`
	MaxWait    caddy.Duration `json:"max_wait,omitempty"`

	manager *manager
}

func (Async) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		ID:  "async",
		New: func() caddy.Module { return new(Async) },
	}
}

func (a *Async) Provision(_ caddy.Context) error {
	if a.Worker == "" {
		return fmt.Errorf("async worker is required")
	}

	maxWait := time.Duration(a.MaxWait)
	if maxWait <= 0 {
		maxWait = 30 * time.Second
	}

	workers := frankenphpCaddy.RegisterWorkers("m#Async", a.Worker, a.NumThreads)
	a.manager = newManager(workers, maxWait)

	globalManagerMu.Lock()
	globalManager = a.manager
	globalManagerMu.Unlock()

	return nil
}

func (a *Async) Cleanup() error {
	globalManagerMu.Lock()
	if globalManager == a.manager {
		globalManager = nil
	}
	globalManagerMu.Unlock()

	a.manager.close()

	return nil
}

func (a *Async) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	for d.Next() {
		for d.NextBlock(0) {
			switch d.Val() {
			case "worker":
				if !d.NextArg() {
					return d.ArgErr()
				}
				a.Worker = d.Val()
			case "num_threads":
				if !d.NextArg() {
					return d.ArgErr()
				}
				n, err := strconv.Atoi(d.Val())
				if err != nil {
					return d.WrapErr(err)
				}
				a.NumThreads = n
			case "max_wait":
				if !d.NextArg() {
					return d.ArgErr()
				}
				duration, err := caddy.ParseDuration(d.Val())
				if err != nil {
					return d.WrapErr(err)
				}
				a.MaxWait = caddy.Duration(duration)
			default:
				return d.Errf(`unrecognized async directive "%s"`, d.Val())
			}
		}
	}

	return nil
}

func parseGlobalOption(d *caddyfile.Dispenser, _ any) (any, error) {
	app := &Async{}
	if err := app.UnmarshalCaddyfile(d); err != nil {
		return nil, err
	}

	return httpcaddyfile.App{
		Name:  "async",
		Value: caddyconfig.JSON(app, nil),
	}, nil
}

var (
	_ caddy.Module       = (*Async)(nil)
	_ caddy.Provisioner  = (*Async)(nil)
	_ caddy.CleanerUpper = (*Async)(nil)
)
