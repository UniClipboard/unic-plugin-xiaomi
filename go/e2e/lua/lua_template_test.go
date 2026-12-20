package luae2e

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/uniclipboard/unic/engine"
	"github.com/uniclipboard/unic/plugin"
	"github.com/uniclipboard/unic/plugin/settings"
)

func TestLuaTemplateEndToEnd(t *testing.T) {
	luaDir := filepath.Join("..", "..", "..", "lua")
	sourceBytes, err := os.ReadFile(filepath.Join(luaDir, "main.lua"))
	if err != nil {
		t.Fatalf("read lua/main.lua: %v", err)
	}
	specBytes, err := os.ReadFile(filepath.Join(luaDir, "spec.toml"))
	if err != nil {
		t.Fatalf("read lua/spec.toml: %v", err)
	}
	schemaBytes, err := os.ReadFile(filepath.Join(luaDir, "settings.schema.json"))
	if err != nil {
		t.Fatalf("read lua/settings.schema.json: %v", err)
	}

	// Verify schema parses cleanly and matches spec.toml settings_sha256.
	if _, err := settings.Parse(schemaBytes); err != nil {
		t.Fatalf("lua settings.schema.json invalid: %v", err)
	}
	sum := sha256.Sum256(schemaBytes)
	wantHash := hex.EncodeToString(sum[:])
	m := regexp.MustCompile(`(?m)^settings_sha256\s*=\s*"([^"]+)"`).FindStringSubmatch(string(specBytes))
	if len(m) < 2 || m[1] != wantHash {
		t.Fatalf("lua/spec.toml settings_sha256 = %v, want %s", m, wantHash)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	eng, err := engine.New(ctx, engine.Options{
		DataDir: dir,
		LuaPlugins: []engine.LuaPluginSpec{
			{
				ID:           "example.starter-lua",
				Version:      "0.1.0",
				APIVersion:   1,
				Capabilities: []string{plugin.CapProcessor, plugin.CapAction},
				Events:       []string{plugin.EventCaptured, plugin.EventReceived},
				Source:       string(sourceBytes),
				Config: plugin.Config{
					"enabled":  true,
					"tag":      "starter:todo",
					"keywords": []any{"TODO", "FIXME"},
					"notify":   false,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("engine.New with Lua plugin: %v", err)
	}
	if err := eng.Start(ctx); err != nil {
		_ = eng.Stop(ctx)
		t.Fatalf("engine.Start: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()
		_ = eng.Stop(stopCtx)
	})

	// 1. Processor tags matching text.
	text := "  FIXME: verify lua sandbox  "
	handle, err := eng.ImportContent(ctx, engine.ContentInput{
		Representations: []engine.RepresentationInput{
			{
				MIME:   "text/plain",
				Size:   int64(len(text)),
				Reader: strings.NewReader(text),
			},
		},
	})
	if err != nil {
		t.Fatalf("ImportContent: %v", err)
	}
	defer func() { _ = eng.ReleaseContent(ctx, handle.LeaseID) }()

	res, err := eng.CommitContent(ctx, engine.CommitRequest{
		RequestID: "lua-match",
		LeaseID:   handle.LeaseID,
	})
	if err != nil {
		t.Fatalf("CommitContent: %v", err)
	}
	item, err := eng.GetItem(ctx, res.HistoryID)
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if !slices.Contains(item.Tags, "starter:todo") {
		t.Fatalf("expected tag starter:todo, got %v", item.Tags)
	}

	// 2. Action transforms text into a new history item.
	trimmed, err := eng.RunAction(ctx, engine.RunActionRequest{
		RequestID: "lua-trim",
		HistoryID: res.HistoryID,
		Key:       "example.starter-lua/trim",
	})
	if err != nil {
		t.Fatalf("RunAction trim: %v", err)
	}
	outHandle, err := eng.RetainHistoryContent(ctx, trimmed.HistoryID)
	if err != nil {
		t.Fatalf("RetainHistoryContent: %v", err)
	}
	defer func() { _ = eng.ReleaseContent(ctx, outHandle.LeaseID) }()

	r, err := eng.ReadContent(ctx, outHandle.LeaseID, outHandle.Content.Parts[0].ID)
	if err != nil {
		t.Fatalf("ReadContent: %v", err)
	}
	defer func() { _ = r.Close() }()

	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if string(got) != "FIXME: verify lua sandbox" {
		t.Fatalf("trim result = %q, want %q", string(got), "FIXME: verify lua sandbox")
	}
}
