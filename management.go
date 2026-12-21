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
		if p.operation != "" && p.lifetime.Err() == nil {
			empty.Available = []string{p.operation}
		}
		return empty, nil
	}
	a := p.active
	if req.Method == "start" {
		if req.Operation == "" || req.Operation != p.operation || req.Run == "" || p.lifetime.Err() != nil {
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

func (p *Plugin) awaitLogin(ctx context.Context, status *mesh.Status) (*attempt, *mesh.Identity) {
	for {
		var a *attempt
		select {
		case <-ctx.Done():
			return nil, nil
		case a = <-p.requests:
		}
		if a.ctx.Err() != nil {
			continue
		}
		i, err := mesh.Enroll(a.ctx, status, func(qr string) {
			p.authMu.Lock()
			defer p.authMu.Unlock()
			if p.active == a && a.ctx.Err() == nil {
				text := "请使用小米手机扫码，并在手机上确认登录。"
				if p.operation == "relogin" {
					text = "请使用小米手机扫码并确认。登录成功后将替换当前登录身份。"
				}
				a.result = plugin.ManagementResult{Status: "running", Kind: "display", Step: "scan", QR: qr, Text: text}
			}
		}, a.ack)
		if err == nil && p.channel(a.ctx, "") == "" {
			status.Set("failed channel unavailable")
			err = plugin.ErrInvalidArgument
		}
		if err == nil && a.ctx.Err() == nil {
			return a, i
		}
		p.authMu.Lock()
		if p.active == a && a.result.Status == "running" {
			a.cancel()
			a.result = plugin.ManagementResult{Status: "failed", Effect: "unknown"}
		}
		p.authMu.Unlock()
	}
}

func (p *Plugin) commitLogin(a *attempt, i *mesh.Identity, status *mesh.Status) bool {
	// Cancellation, refresh or a channel policy change can race teardown.
	allowed := p.channel(a.ctx, "") != ""
	p.authMu.Lock()
	defer p.authMu.Unlock()
	if p.active != a || a.result.Status != "running" {
		return false
	}
	defer a.cancel()
	if a.ctx.Err() != nil || !allowed || i.Save(status) != nil {
		a.result = plugin.ManagementResult{Status: "failed", Effect: "unknown"}
		return false
	}
	p.operation = "relogin"
	a.result = plugin.ManagementResult{Status: "succeeded", Effect: "local"}
	return true
}
