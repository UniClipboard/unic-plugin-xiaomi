package starter

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/uniclipboard/unic/plugin"
	"github.com/uniclipboard/unic/plugin/settings"
)

func TestSchemaUpToDate(t *testing.T) {
	generated, err := settings.Generate[Config]()
	if err != nil {
		t.Fatalf("settings.Generate failed: %v", err)
	}
	want := append(generated, '\n')
	if !bytes.Equal(schemaJSON, want) {
		t.Fatalf("settings.schema.json is out of date; run `go generate ./...` and update spec.toml settings_sha256")
	}
}

func TestSpecMatchesManifest(t *testing.T) {
	raw, err := os.ReadFile("spec.toml")
	if err != nil {
		t.Fatalf("read spec.toml: %v", err)
	}
	manifest := string(raw)
	spec := New().Spec()

	checkField := func(key, want string) {
		t.Helper()
		re := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(key) + `\s*=\s*"([^"]+)"`)
		m := re.FindStringSubmatch(manifest)
		if len(m) < 2 {
			t.Fatalf("spec.toml missing %q", key)
		}
		if m[1] != want {
			t.Fatalf("spec.toml %s = %q, want %q (from Plugin.Spec())", key, m[1], want)
		}
	}

	checkField("id", spec.ID)
	checkField("version", spec.Version)
	checkField("settings_sha256", spec.SettingsSHA256)

	sum := sha256.Sum256(schemaJSON)
	if hex.EncodeToString(sum[:]) != spec.SettingsSHA256 {
		t.Fatalf("SettingsSHA256 mismatch")
	}
}

func TestInitValidation(t *testing.T) {
	p := New()
	if err := p.Init(context.Background(), nil, nil); err != nil {
		t.Fatalf("Init with nil config failed: %v", err)
	}
	if !p.config.Enabled || p.config.Tag != "starter:todo" {
		t.Fatalf("unexpected defaults: %+v", p.config)
	}

	// Unknown keys must be rejected strictly.
	err := p.Init(context.Background(), nil, plugin.Config{"unknown_key": true})
	if !errors.Is(err, plugin.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for unknown key, got %v", err)
	}

	// Empty tag must be rejected.
	err = p.Init(context.Background(), nil, plugin.Config{"tag": "   "})
	if !errors.Is(err, plugin.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for blank tag, got %v", err)
	}
}
