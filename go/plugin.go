package starter

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/UniClipboard/unic-plugin-template/go/internal/logic"
	"github.com/uniclipboard/unic/plugin"
	"github.com/uniclipboard/unic/plugin/settings"
)

// ID and Version MUST match spec.toml exactly.
const (
	ID      = "example.starter"
	Version = "0.1.0"
)

//go:embed settings.schema.json
var schemaJSON []byte

// Plugin adapts the UniClipboard plugin SDK to our domain logic.
// It implements plugin.Plugin, plugin.Processor, and plugin.Actor.
type Plugin struct {
	host   plugin.Host
	config Config
}

// New returns a fresh Plugin instance.
func New() *Plugin {
	return &Plugin{}
}

// Spec declares static plugin metadata. Every field here must stay in sync
// with spec.toml or the host will reject the startup handshake.
func (*Plugin) Spec() plugin.Spec {
	digest := sha256.Sum256(schemaJSON)
	return plugin.Spec{
		ID:             ID,
		Version:        Version,
		APIVersion:     1,
		Capabilities:   []string{plugin.CapProcessor, plugin.CapAction},
		SettingsSHA256: hex.EncodeToString(digest[:]),
		Actions: []plugin.ActionSpec{
			{
				ID:          "trim",
				Title:       "去除首尾空白 / Trim whitespace",
				Accepts:     []string{"text"},
				Placements:  []string{plugin.ActionPlacementHistoryItemMenu, plugin.ActionPlacementHistoryToolbar},
				PostActions: []string{plugin.ActionPostCopy, plugin.ActionPostNotify},
			},
			{
				ID:          "upper",
				Title:       "转为大写 / Uppercase",
				Accepts:     []string{"text"},
				Placements:  []string{plugin.ActionPlacementHistoryItemMenu, plugin.ActionPlacementHistoryToolbar},
				PostActions: []string{plugin.ActionPostCopy, plugin.ActionPostNotify},
			},
		},
	}
}

// Init validates and normalizes configuration against the embedded schema.
// Init must never perform network requests; start background work in Start.
func (p *Plugin) Init(_ context.Context, host plugin.Host, cfg plugin.Config) error {
	doc, err := settings.Parse(schemaJSON)
	if err != nil {
		return plugin.ErrInvalidConfig
	}

	raw := []byte("{}")
	if cfg != nil {
		raw, err = json.Marshal(cfg)
		if err != nil {
			return plugin.ErrInvalidConfig
		}
	}

	normalized, err := doc.Normalize(raw)
	if err != nil {
		return plugin.ErrInvalidConfig
	}

	var next Config
	if err := json.Unmarshal(normalized, &next); err != nil {
		return plugin.ErrInvalidConfig
	}

	next.Tag = strings.TrimSpace(next.Tag)
	if next.Tag == "" || len(next.Tag) > 64 {
		return plugin.ErrInvalidConfig
	}

	p.host = host
	p.config = next
	return nil
}

// Start runs after Init succeeds. Start background goroutines here if needed.
func (*Plugin) Start(context.Context) error { return nil }

// Close must be idempotent and release any resources started in Start.
func (p *Plugin) Close(context.Context) error {
	p.host = nil
	p.config = Config{}
	return nil
}

// Process runs automatically on subscribed clipboard events (captured/received).
// Processors may only mutate metadata (tags, persist, sync, expire) and must
// finish well within the 200ms default timeout.
func (p *Plugin) Process(ctx context.Context, c plugin.ProcessContext) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !p.config.Enabled {
		return nil
	}
	item := c.Item()
	if item.Type != "text" || item.Text == "" {
		return nil
	}
	if !logic.MatchesKeyword(item.Text, p.config.Keywords) {
		return nil
	}
	if err := c.AddTag(p.config.Tag); err != nil {
		return err
	}
	if p.config.Notify && p.host != nil {
		// Privacy rule: never include clipboard text in notifications.
		p.host.Notify(ctx, "Tagged clipboard item as "+p.config.Tag)
	}
	return nil
}

// Run executes a user-triggered Action and produces a new text history item.
// Every successful invocation must call c.SetText exactly once.
func (p *Plugin) Run(ctx context.Context, c plugin.ActionContext) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	item := c.Item()
	if item.Type != "text" {
		return plugin.ErrInvalidArgument
	}
	out, err := logic.TransformText(c.Action(), item.Text)
	if err != nil {
		return plugin.ErrInvalidArgument
	}
	return c.SetText(out)
}
