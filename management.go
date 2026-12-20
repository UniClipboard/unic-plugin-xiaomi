package xiaomi

import (
	"context"
	"time"

	"github.com/UniClipboard/unic-plugin-xiaomi/internal/mesh"
	"github.com/uniclipboard/unic/plugin"
)

// Only the session worker runs enrollment. authMu serializes cancellation
// and replacement with the final local identity commit.
type attempt struct {
	run    string
	ctx    context.Context
	cancel context.CancelFunc
	ack    chan struct{}
	result plugin.ManagementResult
}

const loginSeconds = 120

func (p *Plugin) Manage(_ context.Context, req plugin.ManagementRequest) (plugin.ManagementResult, error) {
	p.authMu.Lock()
	defer p.authMu.Unlock()
	var empty plugin.ManagementResult
	if req.Method == "describe" {
		if p.canLogin {
			empty.Available = []string{"login"}
		}
		return empty, nil
	}
	a := p.active
	if req.Method == "start" {
		if req.Operation != "login" || req.Run == "" || !p.canLogin || p.lifetime.Err() != nil {
			return empty, plugin.ErrInvalidArgument
		}
		if a != nil {
			a.cancel()
		}
		ctx, cancel := context.WithTimeout(p.lifetime, loginSeconds*time.Second)
		a = &attempt{run: req.Run, ctx: ctx, cancel: cancel, ack: make(chan struct{}), result: plugin.ManagementResult{Status: "running", Kind: "wait", Progress: 5, TTLSeconds: loginSeconds}}
		p.active = a
		// Drop a queued, superseded request while the worker unwinds.
		select {
		case <-p.requests:
		default:
		}
		p.requests <- a
		return a.result, nil
	}
	if a == nil || req.Run != a.run {
		return empty, plugin.ErrInvalidArgument
	}
	if a.result.Status != "running" {
		return a.result, nil
	}
	switch req.Method {
	case "read":
	case "submit":
		if !req.Acknowledge || req.Step != "scan" || a.result.Kind != "display" || a.ctx.Err() != nil {
			return empty, plugin.ErrInvalidArgument
		}
		a.result = plugin.ManagementResult{Status: "running", Kind: "wait", Progress: 50}
		close(a.ack)
	case "cancel":
		a.cancel()
		a.result = plugin.ManagementResult{Status: "cancelled", Effect: "unknown"}
	default:
		return empty, plugin.ErrInvalidArgument
	}
	return a.result, nil
}

func (p *Plugin) awaitLogin(ctx context.Context, status *mesh.Status) *mesh.Identity {
	p.authMu.Lock()
	p.canLogin = true
	p.authMu.Unlock()
	for {
		var a *attempt
		select {
		case <-ctx.Done():
			return nil
		case a = <-p.requests:
		}
		if a.ctx.Err() != nil {
			continue
		}
		i, err := mesh.Enroll(a.ctx, status, func(qr string) error {
			if len(qr) > 2048 {
				return plugin.ErrInvalidArgument
			}
			p.authMu.Lock()
			if a.ctx.Err() == nil {
				a.result = plugin.ManagementResult{Status: "running", Kind: "display", Step: "scan", QR: qr, Text: "Scan with Xiaomi Account, approve, then continue."}
			}
			p.authMu.Unlock()
			select {
			case <-a.ctx.Done():
			case <-a.ack:
			}
			return a.ctx.Err()
		})
		if err == nil && p.channel(a.ctx, "") == "" {
			status.Set("failed channel unavailable")
			err = plugin.ErrInvalidArgument
		}
		p.authMu.Lock()
		if p.active != a || a.result.Status != "running" {
			p.authMu.Unlock()
			continue
		}
		if err == nil {
			err = a.ctx.Err()
		}
		if err == nil {
			err = i.Save(status)
		}
		a.cancel()
		if err == nil {
			p.canLogin = false
			a.result = plugin.ManagementResult{Status: "succeeded", Effect: "local"}
			p.authMu.Unlock()
			return i
		}
		a.result = plugin.ManagementResult{Status: "failed", Effect: "unknown"}
		p.authMu.Unlock()
	}
}
