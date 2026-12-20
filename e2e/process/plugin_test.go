package process

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	xiaomi "github.com/UniClipboard/unic-plugin-xiaomi"
	"github.com/UniClipboard/unic-plugin-xiaomi/internal/mesh"
	"github.com/uniclipboard/unic/engine"
	"github.com/uniclipboard/unic/engine/api"
	"github.com/uniclipboard/unic/plugin"
)

func TestMain(m *testing.M) {
	if os.Getenv("XIAOMI_SIM") == "1" {
		sim := newSimulator()
		if sim.restored {
			mark("restoring")
			if i, e := mesh.Restore(); e == nil && i.Peer != "" {
				mark("loaded")
			}
		}
		http.DefaultTransport = sim
		p := xiaomi.New()
		p.Discover = sim.discover
		if plugin.Serve(p) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func startWithFailure(t *testing.T, ctx context.Context, dir, failure string) *engine.Engine {
	t.Helper()
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(exe)
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b)
	spec := xiaomi.New().Spec()
	eng, e := engine.New(ctx, engine.Options{DataDir: dir, Plugins: []api.PluginInstance{{Config: plugin.Config{"login": true}, Process: &api.PluginProcess{Path: exe, SHA256: hex.EncodeToString(sum[:]), Spec: spec, Args: []string{"-test.run=^$"}, Env: []string{"XIAOMI_SIM=1", "SIM_DIR=" + dir, "SIM_FAILURE=" + failure}}}}})
	if e != nil {
		t.Fatal(e)
	}
	if e = eng.Start(ctx); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = eng.Close(context.Background()) })
	return eng
}

func commitText(t *testing.T, ctx context.Context, eng *engine.Engine, reqID api.RequestID, text string) engine.SubmissionResult {
	t.Helper()
	handle, err := eng.ImportContent(ctx, api.ContentInput{
		Representations: []api.RepresentationInput{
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

	res, err := eng.CommitContent(ctx, api.CommitRequest{
		RequestID: reqID,
		LeaseID:   handle.LeaseID,
	})
	if err != nil {
		t.Fatalf("CommitContent: %v", err)
	}
	return res
}

func readHistoryText(t *testing.T, ctx context.Context, eng *engine.Engine, id api.HistoryID) string {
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

func await(t *testing.T, dir, name string) {
	t.Helper()
	for until := time.Now().Add(12 * time.Second); time.Now().Before(until); {
		if _, e := os.Stat(filepath.Join(dir, name)); e == nil {
			return
		}
		if _, e := os.Stat(filepath.Join(dir, "reject")); e == nil {
			t.Fatal("simulator rejected exchange at", name)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timeout at", name)
}

func TestHyperOS(t *testing.T) {
	for _, mode := range []string{"standard", "direct"} {
		t.Run(mode, func(t *testing.T) { runHyperOS(t, mode) })
	}
}
func runHyperOS(t *testing.T, mode string) {
	dir, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	eng := startWithFailure(t, ctx, dir, mode)
	ch, e := eng.AddChannel(ctx, api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"})
	if e != nil {
		t.Fatal(e)
	}
	await(t, dir, "rejected-foreign")
	await(t, dir, "ready")
	awaitStatus(t, dir, "connected")
	t.Log("QR, signed CSR, phone advert and authenticated Mesh passed")
	large := strings.Repeat("界", 1024)
	overflow := commitText(t, ctx, eng, "overflow", large+"x")
	if overflow.SyncDisposition == api.SyncQueued {
		t.Fatal("oversize text was queued")
	}
	res := commitText(t, ctx, eng, "boundary", large)
	await(t, dir, "roundtrip")
	for until := time.Now().Add(5 * time.Second); ; {
		page, e := eng.ListHistory(ctx, api.ListHistoryRequest{Filter: api.HistoryFilter{OriginKinds: []api.HistoryOriginKind{api.OriginKindExternal}}})
		if e != nil {
			t.Fatal(e)
		}
		if len(page.Items) == 1 && readHistoryText(t, ctx, eng, page.Items[0].ID) == "模拟回传" {
			break
		}
		if time.Now().After(until) {
			t.Fatal("inbound history missing or reflected")
		}
		time.Sleep(50 * time.Millisecond)
	}
	op, e := eng.GetOperation(ctx, res.OperationID)
	if e != nil || len(op.Targets) != 1 || op.Targets[0].TargetID != ch.ID || op.Phase != api.PhaseCompleted {
		t.Fatal("target status")
	}
	t.Log("3072-byte transfer, overflow, inbound UTF-8, echo suppression and local status passed")
	await(t, dir, "reconnected")
	if e = eng.Close(ctx); e != nil {
		t.Fatal(e)
	}
	eng = startWithFailure(t, ctx, dir, mode)
	if c, e := eng.GetChannel(ctx, ch.ID); e != nil || !c.Enabled {
		t.Fatal("channel lost on restart")
	}
	await(t, dir, "restoring")
	await(t, dir, "loaded")
	await(t, dir, "rediscovered")
	await(t, dir, "restored")
	if _, e = eng.SetChannelEnabled(ctx, api.SetChannelEnabledRequest{ID: ch.ID, ExpectedRevision: ch.Revision, Enabled: false}); e != nil {
		t.Fatal(e)
	}
	if commitText(t, ctx, eng, "disabled", "synthetic disabled").SyncDisposition == api.SyncQueued {
		t.Fatal("disabled channel was queued")
	}
	t.Log("reconnect, restart without login and disabled channel passed")
}

func awaitStatus(t *testing.T, dir, want string) {
	t.Helper()
	path := filepath.Join(dir, "plugin-data", xiaomi.ID, "status.txt")
	for until := time.Now().Add(4 * time.Second); time.Now().Before(until); {
		if b, e := os.ReadFile(path); e == nil && string(b) == want+"\n" {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("missing expected safe status", want)
}
func TestLoginDiagnostics(t *testing.T) {
	for mode, want := range map[string]string{
		"wrong_key":      "failed identity_verify chain",
		"direct_wrong":   "failed identity_verify issuer_signature",
		"direct_expired": "failed identity_verify validity",
		"direct_foreign": "failed identity_verify subject",
		"non_ca":         "failed identity_verify ca_constraints",
		"bad_ca":         "failed identity_verify ca_encoding",
		"not_ca":         "failed identity_verify issuer_usage",
		"token":          "failed service_token missing_token",
		"cert":           "failed identity_verify subject",
		"http":           "failed ca_request http_403",
		"poll":           "failed qr_confirm rejected",
		"save":           "failed identity_save write",
	} {
		t.Run(mode, func(t *testing.T) {
			dir := must(filepath.EvalSymlinks(t.TempDir()))
			startWithFailure(t, t.Context(), dir, mode)
			awaitStatus(t, dir, want)
			if _, e := os.Stat(filepath.Join(dir, "plugin-data", xiaomi.ID, "login.png")); !os.IsNotExist(e) {
				t.Fatal("QR retained")
			}
		})
	}
}

func TestLegacyIssuer(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	eng := startWithFailure(t, t.Context(), dir, "legacy")
	if _, e := eng.AddChannel(t.Context(), api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); e != nil {
		t.Fatal(e)
	}
	awaitStatus(t, dir, "connected")
}
func TestDiscoveryAccount(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	eng := startWithFailure(t, t.Context(), dir, "account")
	if _, e := eng.AddChannel(t.Context(), api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); e != nil {
		t.Fatal(e)
	}
	awaitStatus(t, dir, "discovering account_mismatch")
}
