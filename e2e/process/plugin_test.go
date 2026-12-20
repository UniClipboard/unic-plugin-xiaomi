package process

import (
	"context"
	"crypto/rand"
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
	eng, e := engine.New(ctx, engine.Options{DataDir: dir, Plugins: []api.PluginInstance{{Process: &api.PluginProcess{Path: exe, SHA256: hex.EncodeToString(sum[:]), Spec: spec, Args: []string{"-test.run=^$"}, Env: []string{"XIAOMI_SIM=1", "SIM_DIR=" + dir, "SIM_FAILURE=" + failure}}}}})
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
	exerciseLogin(t, ctx, eng, dir, false)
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
			eng := startWithFailure(t, t.Context(), dir, mode)
			if _, err := eng.AddChannel(t.Context(), api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); err != nil {
				t.Fatal(err)
			}
			exerciseLogin(t, t.Context(), eng, dir, false)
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
	exerciseLogin(t, t.Context(), eng, dir, false)
	awaitStatus(t, dir, "connected")
}
func TestDiscoveryAccount(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	eng := startWithFailure(t, t.Context(), dir, "account")
	if _, e := eng.AddChannel(t.Context(), api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); e != nil {
		t.Fatal(e)
	}
	exerciseLogin(t, t.Context(), eng, dir, false)
	awaitStatus(t, dir, "discovering account_mismatch")
}

// Exercise the same command sequence as Desktop, including a lost challenge,
// rejected authorization, late certificate, failed local commit and retry.
func TestSettingsLogin(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	eng := startWithFailure(t, ctx, dir, "settings")
	awaitStatus(t, dir, "signed_out")
	if _, err := eng.AddChannel(ctx, api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); err != nil {
		t.Fatal(err)
	}
	exerciseLogin(t, ctx, eng, dir, true)
}

func exerciseLogin(t *testing.T, ctx context.Context, eng *engine.Engine, dir string, full bool) {
	t.Helper()
	cmd := api.ManagementCommand{Instance: xiaomi.ID, Authorization: rand.Text() + rand.Text(), Profile: "instance-display-wait-v1"}
	call := func(method string) api.ManagementSnapshot {
		t.Helper()
		cmd.Method = method
		cmd.Request = rand.Text()
		out, err := eng.ManagePlugin(ctx, cmd)
		if err != nil || method != "reveal" && (out.QR != "" || out.Text != "") {
			t.Fatal("management call failed or disclosed challenge", method)
		}
		return out
	}
	desc := call("describe")
	if len(desc.Available) != 1 || desc.Available[0] != "login" {
		t.Fatal("login missing")
	}
	cmd.Subject = desc.Subject
	wait := func() api.ManagementSnapshot {
		t.Helper()
		for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
			out := call("read")
			if out.Kind != "wait" {
				return out
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("management timeout")
		return api.ManagementSnapshot{}
	}
	root := filepath.Join(dir, "plugin-data", xiaomi.ID)
	identity := filepath.Join(root, "identity.json")
	start := func() {
		t.Helper()
		if _, err := os.Stat(identity); !os.IsNotExist(err) {
			t.Fatal("premature identity")
		}
		cmd.ManagementRequest = plugin.ManagementRequest{Operation: "login"}
		before := time.Now()
		cmd.Run = call("start").Run
		out := wait()
		cmd.Revision, cmd.Step = out.Revision, out.Step
		if out.Kind != "display" || out.Expires <= time.Now().UnixMilli() || call("reveal").QR != "https://account.xiaomi.com/synthetic" {
			t.Fatal("challenge missing")
		}
		if _, err := eng.ManagePlugin(ctx, cmd); err == nil {
			t.Fatal("second reveal")
		}
		if _, err := os.Stat(filepath.Join(root, "login.png")); !os.IsNotExist(err) {
			t.Fatal("file challenge")
		}
		t.Log("start to reveal", time.Since(before))
		cmd.Acknowledge = true
	}
	if !full {
		start()
		call("submit")
		wait()
		return
	}
	if os.Getenv("XIAOMI_E2E_EXPIRY") == "1" {
		start()
		time.Sleep(time.Until(time.UnixMilli(call("read").Expires)) + 200*time.Millisecond)
		if call("read").Status != "interrupted" {
			t.Fatal("expired challenge still active")
		}
		cmd.Method, cmd.Request = "submit", rand.Text()
		if _, err := eng.ManagePlugin(ctx, cmd); err == nil {
			t.Fatal("expired submit")
		}
		t.Log("expired challenge rejected")
	}
	start()
	stale := cmd
	if call("cancel").Status != "cancelled" {
		t.Fatal("cancel")
	}
	start()
	stale.Method, stale.Request = "submit", rand.Text()
	if _, err := eng.ManagePlugin(ctx, stale); err == nil {
		t.Fatal("stale submit")
	}
	call("submit")
	if wait().Status != "failed" {
		t.Fatal("rejection")
	}
	start()
	call("submit")
	await(t, dir, "pending")
	if call("cancel").Status != "cancelled" {
		t.Fatal("late cancel")
	}
	await(t, dir, "late")
	start()
	if err := os.Mkdir(identity, 0700); err != nil {
		t.Fatal(err)
	}
	call("submit")
	if wait().Status != "failed" {
		t.Fatal("save failure")
	}
	if err := os.Remove(identity); err != nil {
		t.Fatal(err)
	}
	start()
	call("submit")
	if wait().Status != "succeeded" {
		t.Fatal("retry")
	}
	if info, err := os.Stat(identity); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("private identity missing")
	}
	awaitStatus(t, dir, "connected")
	if len(call("describe").Available) != 0 {
		t.Fatal("unexpected replacement login")
	}
}
