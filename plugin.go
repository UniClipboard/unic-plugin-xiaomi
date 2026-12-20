package xiaomi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/UniClipboard/unic-plugin-xiaomi/internal/mesh"
	"github.com/uniclipboard/unic/plugin"
)

const (
	ID      = "unic.xiaomi"
	Version = "0.1.30"
)
const mime = "text/plain"

//go:embed settings.schema.json
var schema []byte

type receiver interface {
	plugin.Receiver
	plugin.ChannelAuthorizer
	plugin.ChannelResolver
}

type job struct {
	host    plugin.SyncHost
	target  string
	data    []byte
	kind    string
	expires time.Time
}

type Plugin struct {
	Discover func(context.Context, *mesh.Identity) (mesh.Phone, error)
	recv     receiver
	login    bool
	authMu   sync.Mutex
	active   *attempt
	lifetime context.Context
	requests chan *attempt
	canLogin bool

	cancel  context.CancelFunc
	done    chan struct{}
	mu      sync.Mutex
	ready   bool
	pending *job
	closed  bool
	recent  [32]fingerprint
	cursor  int
}

type fingerprint struct {
	digest  [32]byte
	at      time.Time
	inbound bool
}

func New() *Plugin { return &Plugin{Discover: mesh.Discover} }

func (*Plugin) Spec() plugin.Spec {
	return plugin.Spec{
		ID: ID, Version: Version, APIVersion: 1,
		Management:    []plugin.ManagementOperation{{ID: "login", Label: "Xiaomi QR sign-in"}},
		Capabilities:  []string{plugin.CapSyncBackend, plugin.CapOriginalReceive + "image/jpeg", plugin.CapOriginalSend + "image/jpeg"},
		TransportKind: plugin.TransportObjectStore, ExternalChannels: true,
		SettingsSHA256: fmt.Sprintf("%x", sha256.Sum256(schema)),
	}
}

func (p *Plugin) SetReceiver(r plugin.Receiver) { p.recv, _ = r.(receiver) }

func (p *Plugin) Init(_ context.Context, _ plugin.Host, c plugin.Config) error {
	for k, v := range c {
		b, ok := v.(bool)
		if !ok || k != "login" {
			return plugin.ErrInvalidConfig
		}
		p.login = b
	}

	return nil
}

func (p *Plugin) Start(context.Context) error {
	if p.recv == nil {
		return errors.New("channel authorization unavailable")
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.lifetime = ctx
	p.requests = make(chan *attempt, 1)
	p.done = make(chan struct{})
	go func() { defer close(p.done); defer p.finish(); p.run(ctx) }()
	return nil
}

func (p *Plugin) Close(ctx context.Context) error {
	if p.cancel == nil {
		return nil
	}
	p.cancel()
	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Plugin) finish() {
	p.mu.Lock()
	p.closed = true
	j := p.pending
	p.pending = nil
	p.mu.Unlock()
	if j != nil {
		j.host.Report(j.target, plugin.SyncFailed, nil)
	}
}

func payload(ctx context.Context, v plugin.SyncView) ([]byte, string, error) {
	for _, kind := range []string{"image/jpeg", "image/png", mime} {
		for _, part := range v.Parts {
			if part.File || part.MIME != kind {
				continue
			}
			limit := int64(mesh.MaxImage)
			if kind == mime {
				limit = mesh.Limit
			}
			if part.Size <= 0 || part.Size > limit {
				return nil, "", plugin.ErrInvalidArgument
			}
			r, e := part.Open(ctx)
			if e != nil {
				return nil, "", plugin.ErrInvalidArgument
			}
			defer r.Close()
			b, e := io.ReadAll(io.LimitReader(r, part.Size+1))
			if e != nil || int64(len(b)) != part.Size || kind == mime && !mesh.Valid(b) {
				return nil, "", plugin.ErrInvalidArgument
			}
			if kind != mime {
				if _, err := mesh.ValidateImage(b, kind); err != nil {
					return nil, "", plugin.ErrInvalidArgument
				}
			}
			return b, kind, nil
		}
	}
	return nil, "", nil
}

func (p *Plugin) channel(ctx context.Context, kind string) string {
	id, e := p.recv.ResolveChannel(ctx, []byte("local:HyperOS"))
	if e != nil || id == "" {
		return ""
	}
	ok, e := p.recv.AuthorizeChannel(ctx, id, kind)
	if e != nil || !ok {
		return ""
	}
	return id
}

func (p *Plugin) Submit(ctx context.Context, v plugin.SyncView, h plugin.SyncHost) (bool, error) {
	if len(v.Targets) == 0 {
		return false, nil
	}
	b, kind, e := payload(ctx, v)
	if e != nil || b == nil {
		return false, e
	}
	id := p.channel(ctx, "")
	if id == "" {
		return false, nil
	}
	if e = h.Register(v.Targets); e != nil {
		return false, e
	}
	matched := false
	for _, t := range v.Targets {
		if t != id {
			h.Report(t, plugin.SyncFailed, nil)
		} else {
			matched = true
		}
	}
	if !matched {
		return true, nil
	}
	p.mu.Lock()
	if p.closed || !p.ready || ctx.Err() != nil {
		p.mu.Unlock()
		h.Report(id, plugin.SyncFailed, nil)
		return true, nil
	}
	old := p.pending
	p.pending = &job{h, id, b, kind, time.Now().Add(25 * time.Second)}
	p.mu.Unlock()
	if old != nil {
		old.host.Report(old.target, plugin.SyncSuperseded, nil)
	}
	return true, nil
}

func (p *Plugin) take() *job {
	p.mu.Lock()
	defer p.mu.Unlock()
	j := p.pending
	p.pending = nil
	return j
}

func (p *Plugin) run(ctx context.Context) {
	os.Remove(mesh.QR)
	var status mesh.Status
	status.Set("identity_restore")
	i, e := mesh.Restore()
	if errors.Is(e, os.ErrNotExist) {
		if p.login {
			i, e = mesh.Enroll(ctx, &status, nil)
			if e == nil {
				e = i.Save(&status)
			}
		} else {
			status.Set("signed_out")
		}
		if e != nil {
			i = p.awaitLogin(ctx, &status)
			if i == nil {
				return
			}
		}
	} else if e != nil {
		status.Set("failed identity_restore invalid_or_unreadable")
		return
	}
	p.mu.Lock()
	p.ready = true
	p.mu.Unlock()
	defer status.Set("stopped")
	delay := time.Second
	for ctx.Err() == nil {
		id := p.channel(ctx, "")
		if id == "" {
			status.Set("waiting_for_channel")
		} else {
			status.Discovery(nil)
			phone, err := p.Discover(ctx, i)
			status.Discovery(err)
			if err == nil && p.channel(ctx, "") == id {
				status.Set("mesh_handshake")
				session, err := mesh.Connect(ctx, i, phone)
				if err == nil {
					delay = time.Second
					status.Set("connected")
					p.exchange(ctx, id, session, i, &status)
					status.Set("disconnected")
					session.Close()
				} else {
					status.Fail(err)
				}
			}
		}
		if j := p.take(); j != nil {
			j.host.Report(j.target, plugin.SyncFailed, nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(delay*2, 15*time.Second)
	}
}

func (p *Plugin) echo(b []byte, inbound bool) bool {
	h := sha256.Sum256(b)
	for _, v := range p.recent {
		if v.digest == h && (inbound || v.inbound) && time.Since(v.at) < 10*time.Second {
			return true
		}
	}
	return false
}

func (p *Plugin) remember(b []byte, inbound bool) {
	p.recent[p.cursor] = fingerprint{sha256.Sum256(b), time.Now(), inbound}
	p.cursor = (p.cursor + 1) % len(p.recent)
}

func (p *Plugin) exchange(ctx context.Context, id string, s *mesh.Session, i *mesh.Identity, status *mesh.Status) {
	check := time.Now()
	for ctx.Err() == nil {
		if time.Since(check) > 5*time.Second {
			if p.channel(ctx, "") != id {
				return
			}
			check = time.Now()
		}
		if j := p.take(); j != nil {
			j.host.Report(j.target, plugin.SyncSending, nil)
			switch {
			case j.target != id || time.Now().After(j.expires) || p.channel(ctx, "") != id:
				j.host.Report(j.target, plugin.SyncFailed, nil)
			case p.echo(j.data, false):
				j.host.Report(id, plugin.SyncSuperseded, nil)
			case s.Publish(i, j.data, j.kind) != nil:
				j.host.Report(id, plugin.SyncFailed, nil)
				return
			default:
				if j.kind == mime {
					status.Set("connected sent_locally")
				} else {
					status.Set("connected image_announced")
				}
				p.remember(j.data, false)
				j.host.Report(id, plugin.SyncSent, nil)
			}
		}
		b, e := s.Poll(i)
		if e == nil {
			allowed := func() bool {
				p.mu.Lock()
				defer p.mu.Unlock()
				return !p.closed && p.pending == nil && ctx.Err() == nil
			}
			if err := s.Accept(ctx, i, allowed, status); err != nil {
				status.Fail(err)
			}
			if s.Offer != nil && p.channel(ctx, "") == id {
				if err := s.Serve(ctx, i, allowed, status); err != nil {
					status.Fail(err)
				}
			}
		}
		if e != nil {
			return
		}
		kind := mime
		if offer := s.Image; offer != nil {
			s.Image = nil
			ok, err := p.recv.AuthorizeChannel(ctx, id, offer.MIME)
			if err != nil || !ok {
				status.Set("connected image_denied")
				continue
			}
			status.Set("connected image_pull")
			b, kind, e = s.Pull(ctx, i, *offer)
			if e != nil {
				status.Fail(e)
				continue
			}
		}
		if b == nil || p.echo(b, true) || p.channel(ctx, kind) != id {
			continue
		}
		err := p.recv.Receive(ctx, id, plugin.Received{Transfer: rand.Text(), View: fmt.Sprintf("%x", sha256.Sum256(b)), Parts: []plugin.ReceivedPart{{MIME: kind, Data: b}}})
		if err != nil {
			status.Set("connected receive_error")
		} else {
			p.remember(b, true)
			status.Set("connected received")
		}
	}
}
