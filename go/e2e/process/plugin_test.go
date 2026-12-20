package process

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	starter "github.com/UniClipboard/unic-plugin-template/go"
	"github.com/uniclipboard/unic/engine"
	"github.com/uniclipboard/unic/plugin"
)

// TestMain lets this test binary re-exec itself as the real external plugin
// subprocess. That exercises the full stdin/stdout binary-frame RPC protocol
// against a real engine.Engine without needing an external unicd daemon.
func TestMain(m *testing.M) {
	if os.Getenv("UNIC_STARTER_HELPER") == "1" {
		if err := plugin.Serve(starter.New()); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type harness struct {
	eng           *engine.Engine
	mu            sync.Mutex
	notifications []string
}

func startHarness(t *testing.T, cfg plugin.Config) *harness {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(binary)

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	h := &harness{}
	eng, err := engine.New(ctx, engine.Options{
		DataDir: dir,
		PluginNotify: func(_ engine.PluginID, message string) {
			h.mu.Lock()
			h.notifications = append(h.notifications, message)
			h.mu.Unlock()
		},
		Plugins: []engine.PluginInstance{
			{
				ID:     engine.PluginID(starter.ID),
				Config: cfg,
				Events: []string{plugin.EventCaptured, plugin.EventReceived},
				Process: &engine.PluginProcess{
					Path:   exe,
					SHA256: hex.EncodeToString(sum[:]),
					Spec:   starter.New().Spec(),
					Args:   []string{"-test.run=^$"},
					Env:    []string{"UNIC_STARTER_HELPER=1"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("engine.New failed: %v", err)
	}
	if err := eng.Start(ctx); err != nil {
		_ = eng.Stop(ctx)
		t.Fatalf("engine.Start failed: %v", err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()
		_ = eng.Stop(stopCtx)
	})
	h.eng = eng
	return h
}

func commitText(t *testing.T, ctx context.Context, eng *engine.Engine, reqID engine.RequestID, text string) engine.HistoryID {
	t.Helper()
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
		RequestID: reqID,
		LeaseID:   handle.LeaseID,
	})
	if err != nil {
		t.Fatalf("CommitContent: %v", err)
	}
	return res.HistoryID
}

func readHistoryText(t *testing.T, ctx context.Context, eng *engine.Engine, id engine.HistoryID) string {
	t.Helper()
	handle, err := eng.RetainHistoryContent(ctx, id)
	if err != nil {
		t.Fatalf("RetainHistoryContent: %v", err)
	}
	defer func() { _ = eng.ReleaseContent(ctx, handle.LeaseID) }()

	r, err := eng.ReadContent(ctx, handle.LeaseID, handle.Content.Parts[0].ID)
	if err != nil {
		t.Fatalf("ReadContent: %v", err)
	}
	defer func() { _ = r.Close() }()

	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	return string(data)
}

func TestProcessorTagsMatchingTextAndNotifies(t *testing.T) {
	h := startHarness(t, plugin.Config{
		"enabled":  true,
		"tag":      "starter:todo",
		"keywords": []string{"TODO", "FIXME"},
		"notify":   true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Matching text should be tagged without mutating the text.
	matchID := commitText(t, ctx, h.eng, "req-match", "  todo: ship plugin template  ")
	item, err := h.eng.GetItem(ctx, matchID)
	if err != nil {
		t.Fatalf("GetItem: %v", err)
	}
	if !slices.Contains(item.Tags, "starter:todo") {
		t.Fatalf("expected tag starter:todo, got %v", item.Tags)
	}

	// Non-matching text should not receive the tag.
	plainID := commitText(t, ctx, h.eng, "req-plain", "regular clipboard note")
	item2, err := h.eng.GetItem(ctx, plainID)
	if err != nil {
		t.Fatalf("GetItem plain: %v", err)
	}
	if slices.Contains(item2.Tags, "starter:todo") {
		t.Fatalf("did not expect starter:todo on plain text, got %v", item2.Tags)
	}

	// Notification should fire without leaking clipboard text.
	h.mu.Lock()
	notifs := slices.Clone(h.notifications)
	h.mu.Unlock()
	if len(notifs) == 0 {
		t.Fatalf("expected a notification when notify=true")
	}
	for _, n := range notifs {
		if strings.Contains(n, "ship plugin template") {
			t.Fatalf("notification leaked clipboard text: %q", n)
		}
	}
}

func TestActionsTransformTextIntoNewHistoryItem(t *testing.T) {
	h := startHarness(t, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	srcID := commitText(t, ctx, h.eng, "req-action-src", "  hello unic  ")

	actions, err := h.eng.ListActions(ctx)
	if err != nil {
		t.Fatalf("ListActions: %v", err)
	}
	if len(actions) != 2 {
		t.Fatalf("expected 2 actions, got %d (%+v)", len(actions), actions)
	}

	trimmed, err := h.eng.RunAction(ctx, engine.RunActionRequest{
		RequestID: "act-trim",
		HistoryID: srcID,
		Key:       starter.ID + "/trim",
	})
	if err != nil {
		t.Fatalf("RunAction trim: %v", err)
	}
	if trimmed.HistoryID == srcID {
		t.Fatalf("expected action to create a new history item")
	}
	if got := readHistoryText(t, ctx, h.eng, trimmed.HistoryID); got != "hello unic" {
		t.Fatalf("trim result = %q, want %q", got, "hello unic")
	}

	upper, err := h.eng.RunAction(ctx, engine.RunActionRequest{
		RequestID: "act-upper",
		HistoryID: trimmed.HistoryID,
		Key:       starter.ID + "/upper",
	})
	if err != nil {
		t.Fatalf("RunAction upper: %v", err)
	}
	if got := readHistoryText(t, ctx, h.eng, upper.HistoryID); got != "HELLO UNIC" {
		t.Fatalf("upper result = %q, want %q", got, "HELLO UNIC")
	}
}
