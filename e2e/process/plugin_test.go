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
	"strconv"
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
	exerciseLogin(t, ctx, eng, dir)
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
	settingsDriver(t, ctx, eng, dir, "relogin")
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
			exerciseLogin(t, t.Context(), eng, dir)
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
	exerciseLogin(t, t.Context(), eng, dir)
	awaitStatus(t, dir, "connected")
}
func TestDiscoveryAccount(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	eng := startWithFailure(t, t.Context(), dir, "account")
	if _, e := eng.AddChannel(t.Context(), api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); e != nil {
		t.Fatal(e)
	}
	exerciseLogin(t, t.Context(), eng, dir)
	awaitStatus(t, dir, "discovering account_mismatch")
}

// loginDriver follows Desktop's management sequence against a real process.
type loginDriver struct {
	t                 *testing.T
	ctx               context.Context
	eng               *engine.Engine
	cmd               api.ManagementCommand
	dir, identity, id string
	operation         string
	saved             [sha256.Size]byte
	attempt           int
	started           time.Time
}

func newLogin(t *testing.T, ctx context.Context, eng *engine.Engine, dir string) *loginDriver {
	t.Helper()
	return settingsDriver(t, ctx, eng, dir, "login")
}

func settingsDriver(t *testing.T, ctx context.Context, eng *engine.Engine, dir, operation string) *loginDriver {
	t.Helper()
	d := &loginDriver{t: t, ctx: ctx, eng: eng, dir: dir, identity: filepath.Join(dir, "plugin-data", xiaomi.ID, "identity.json"),
		cmd: api.ManagementCommand{Instance: xiaomi.ID, Authorization: rand.Text() + rand.Text(), Profile: "instance-display-wait-v1"}}
	d.selectOperation(operation)
	return d
}

// Desktop describes the instance once on entry and again after an operation.
func (d *loginDriver) selectOperation(operation string) {
	d.t.Helper()
	d.cmd.ManagementRequest = plugin.ManagementRequest{}
	desc := d.call("describe")
	if len(desc.Available) != 1 || desc.Available[0] != operation {
		d.t.Fatalf("expected only %s in plugin settings, got %v", operation, desc.Available)
	}
	d.cmd.Subject = desc.Subject
	d.operation = operation
	if operation == "relogin" {
		d.saved = d.identityDigest()
		stale := d.cmd
		stale.Method, stale.Operation, stale.Request = "start", "login", rand.Text()
		if result, err := d.eng.ManagePlugin(d.ctx, stale); err != nil || result.Status != "interrupted" {
			d.t.Fatal("Engine did not interrupt an unavailable first-login action")
		}
	}
}

// A peer pin writes the identity a second time. The OS can reuse the
// original inode, so compare the synthetic file contents without logging them.
func (d *loginDriver) identityDigest() [sha256.Size]byte {
	d.t.Helper()
	b, err := os.ReadFile(d.identity)
	if err != nil {
		d.t.Fatal("saved identity missing")
	}
	return sha256.Sum256(b)
}

func (d *loginDriver) unchanged() {
	d.t.Helper()
	if d.operation == "login" {
		absent(d.t, d.identity)
	} else if d.saved != d.identityDigest() {
		d.t.Fatal("saved identity changed before completion")
	}
}

func (d *loginDriver) call(method string) api.ManagementSnapshot {
	d.t.Helper()
	d.cmd.Method, d.cmd.Request = method, rand.Text()
	out, err := d.eng.ManagePlugin(d.ctx, d.cmd)
	if err != nil || method != "reveal" && (out.QR != "" || out.Text != "") {
		d.t.Fatal("management call failed or disclosed challenge", method)
	}
	return out
}

func (d *loginDriver) wait() api.ManagementSnapshot {
	d.t.Helper()
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); {
		if out := d.call("read"); out.Kind != "wait" {
			return out
		}
		time.Sleep(20 * time.Millisecond)
	}
	d.t.Fatal("management timeout")
	return api.ManagementSnapshot{}
}

func (d *loginDriver) signal(event string) {
	d.t.Helper()
	if err := os.WriteFile(filepath.Join(d.dir, event+"-"+d.id), nil, 0600); err != nil {
		d.t.Fatal("cannot signal phone")
	}
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unexpected", filepath.Base(path))
	}
}

func (d *loginDriver) start(events ...string) {
	d.t.Helper()
	d.unchanged()
	d.attempt++
	d.id = strconv.Itoa(d.attempt)
	for _, event := range events {
		d.signal(event)
	}
	d.cmd.ManagementRequest = plugin.ManagementRequest{Operation: d.operation}
	d.started = time.Now()
	d.cmd.Run = d.call("start").Run
}

func (d *loginDriver) reveal() {
	d.t.Helper()
	out := d.wait()
	if out.Kind != "display" || out.Expires <= time.Now().UnixMilli() {
		d.t.Fatal("challenge missing")
	}
	if _, err := os.Stat(filepath.Join(d.dir, "written-"+d.id)); err != nil {
		d.t.Fatal("no matching poll at display (simulated 70036)")
	}
	d.cmd.Revision, d.cmd.Step = out.Revision, out.Step
	if d.call("reveal").QR != "https://account.xiaomi.com/synthetic/"+d.id {
		d.t.Fatal("stale challenge")
	}
	if _, err := d.eng.ManagePlugin(d.ctx, d.cmd); err == nil {
		d.t.Fatal("second reveal")
	}
	absent(d.t, filepath.Join(filepath.Dir(d.identity), "login.png"))
	d.t.Log("start to reveal", time.Since(d.started))
	d.cmd.Acknowledge = true
}

func (d *loginDriver) cancel() {
	d.t.Helper()
	if d.call("cancel").Status != "cancelled" {
		d.t.Fatal("cancel")
	}
	d.unchanged()
}

func exerciseLogin(t *testing.T, ctx context.Context, eng *engine.Engine, dir string) {
	t.Helper()
	d := newLogin(t, ctx, eng, dir)
	d.start()
	d.reveal()
	d.signal("phone")
	d.call("submit")
	d.wait()
}

func TestQRScanOrder(t *testing.T) {
	orders := []string{"scan-first", "continue-first", "http2", "slow-connect", "slow-write", "failed-write", "cancel-write", "cancel-after-scan", "restart-pending"}
	if os.Getenv("XIAOMI_E2E_EXPIRY") == "1" {
		orders = append(orders, "idle")
	}
	for _, order := range orders {
		t.Run(order, func(t *testing.T) {
			dir := must(filepath.EvalSymlinks(t.TempDir()))
			ctx := t.Context()
			eng := startWithFailure(t, ctx, dir, "order")
			if _, err := eng.AddChannel(ctx, api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); err != nil {
				t.Fatal(err)
			}
			d := newLogin(t, ctx, eng, dir)
			switch order {
			case "slow-connect", "slow-write", "failed-write", "cancel-write", "http2":
				switch order {
				case "slow-connect":
					d.start("hold-dial")
					await(t, dir, "dialing-1")
				case "http2":
					d.start("http2")
					await(t, dir, "writing-1")
				default:
					d.start("hold")
					await(t, dir, "writing-1")
				}
				for until := time.Now().Add(300 * time.Millisecond); time.Now().Before(until); {
					if d.call("read").Kind != "wait" {
						t.Fatal("display before write completed")
					}
					time.Sleep(20 * time.Millisecond)
				}
				absent(t, filepath.Join(dir, "written-1"))
				absent(t, filepath.Join(dir, "received-1"))
				if order == "cancel-write" {
					d.cancel()
					await(t, dir, "stopped-1")
					return
				}
				if order == "failed-write" {
					d.signal("fail")
					d.signal("release")
					if d.wait().Status != "failed" {
						t.Fatal("failed write offered a challenge")
					}
					absent(t, filepath.Join(dir, "written-1"))
					absent(t, d.identity)
					return
				}
				d.signal("release")
			default:
				d.start()
			}
			d.reveal()
			if order == "idle" {
				time.Sleep(11 * time.Second)
				await(t, dir, "received-1")
				t.Log("one matching poll before Continue after 11s")
			}
			if order == "continue-first" {
				d.call("submit")
				if retry, err := eng.ManagePlugin(ctx, d.cmd); err != nil || retry.Kind != "wait" {
					t.Fatal("lost receipt replay")
				}
				d.cmd.Request = rand.Text()
				if _, err := eng.ManagePlugin(ctx, d.cmd); err == nil {
					t.Fatal("duplicate receipt accepted")
				}
				absent(t, d.identity)
				absent(t, filepath.Join(dir, "exchange-1"))
				d.signal("phone")
			} else {
				d.signal("phone")
				awaitStatus(t, dir, "qr_confirm")
				if d.call("read").Kind != "display" {
					t.Fatal("advanced without Continue")
				}
				absent(t, filepath.Join(dir, "exchange-1"))
				absent(t, d.identity)
				switch order {
				case "cancel-after-scan":
					d.cancel()
					return
				case "restart-pending":
					if err := eng.Close(ctx); err != nil {
						t.Fatal("shutdown with pending approval")
					}
					restarted := startWithFailure(t, ctx, dir, "order")
					awaitStatus(t, dir, "signed_out")
					fresh := newLogin(t, ctx, restarted, dir)
					if fresh.cmd.Subject == d.cmd.Subject {
						t.Fatal("reused generation")
					}
					d.cmd.Method, d.cmd.Request = "submit", rand.Text()
					if _, err := restarted.ManagePlugin(ctx, d.cmd); err == nil {
						t.Fatal("accepted pre-restart receipt")
					}
					absent(t, d.identity)
					return
				}
				d.call("submit")
			}
			if d.wait().Status != "succeeded" {
				t.Fatal("login failed")
			}
		})
	}
}

// Exercise refresh, rejection, stale work, a failed local commit and retry.
func TestSettingsLogin(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	eng := startWithFailure(t, ctx, dir, "settings")
	awaitStatus(t, dir, "signed_out")
	if _, err := eng.AddChannel(ctx, api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"}); err != nil {
		t.Fatal(err)
	}
	d := newLogin(t, ctx, eng, dir)
	if os.Getenv("XIAOMI_E2E_EXPIRY") == "1" {
		d.start()
		d.reveal()
		time.Sleep(time.Until(time.UnixMilli(d.call("read").Expires)) + 200*time.Millisecond)
		if d.call("read").Status != "interrupted" {
			t.Fatal("expired challenge still active")
		}
		d.cmd.Method, d.cmd.Request = "submit", rand.Text()
		if _, err := eng.ManagePlugin(ctx, d.cmd); err == nil {
			t.Fatal("expired submit")
		}
		await(t, dir, "stopped-"+d.id)
		absent(t, d.identity)
		t.Log("expired challenge rejected")
	}
	d.start()
	d.reveal()
	stale, oldID := d.cmd, d.id
	d.cancel()
	d.start("deny")
	await(t, dir, "stopped-"+oldID)
	d.reveal()
	stale.Method, stale.Request = "submit", rand.Text()
	if _, err := eng.ManagePlugin(ctx, stale); err == nil {
		t.Fatal("stale submit")
	}
	t.Log("refresh stopped the old poll and rejected its receipt")
	d.signal("phone")
	d.call("submit")
	if d.wait().Status != "failed" {
		t.Fatal("rejection")
	}
	d.start("delay-cert")
	d.reveal()
	d.signal("phone")
	d.call("submit")
	await(t, dir, "pending")
	d.cancel()
	d.start()
	d.signal("release-cert")
	await(t, dir, "late")
	d.reveal()
	absent(t, d.identity)
	t.Log("late certificate could not commit or replace the new challenge")
	if err := os.Mkdir(d.identity, 0700); err != nil {
		t.Fatal(err)
	}
	d.signal("phone")
	d.call("submit")
	if d.wait().Status != "failed" {
		t.Fatal("save failure")
	}
	if err := os.Remove(d.identity); err != nil {
		t.Fatal(err)
	}
	d.start()
	d.reveal()
	d.signal("phone")
	d.call("submit")
	if d.wait().Status != "succeeded" {
		t.Fatal("retry")
	}
	if info, err := os.Stat(d.identity); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("private identity missing")
	}
	awaitStatus(t, dir, "connected")
	d.selectOperation("relogin")
}

// Keep the authenticated KCP link during a replacement. The phone checks
// that both sessions receive the same publication despite echo suppression.
func TestSettingsRelogin(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	eng := startWithFailure(t, ctx, dir, "relogin")
	ch, err := eng.AddChannel(ctx, api.AddChannelRequest{BackendID: xiaomi.ID, RemoteContext: []byte("local:HyperOS"), ReportedName: "HyperOS"})
	if err != nil {
		t.Fatal(err)
	}
	d := newLogin(t, ctx, eng, dir)
	d.start()
	d.reveal()
	d.signal("phone")
	d.call("submit")
	if d.wait().Status != "succeeded" {
		t.Fatal("initial sign-in failed")
	}
	await(t, dir, "link-2")
	d.selectOperation("relogin")
	d.start()
	d.reveal()
	d.signal("phone")
	await(t, dir, "received-"+d.id)
	commitText(t, ctx, eng, "old-link", "synthetic link check")
	await(t, dir, "sent-2")
	d.unchanged()
	d.cancel()
	t.Log("previous phone still received the publication during replacement")
	d.start("deny")
	d.reveal()
	d.call("submit")
	d.signal("phone")
	if d.wait().Status != "failed" {
		t.Fatal("denied replacement")
	}
	d.unchanged()
	d.start("delay-cert")
	d.reveal()
	d.signal("phone")
	d.call("submit")
	await(t, dir, "pending")
	stale := d.cmd
	d.cancel()
	d.start("bad-cert")
	d.signal("release-cert")
	await(t, dir, "late")
	d.reveal()
	stale.Request = rand.Text()
	if _, err := eng.ManagePlugin(ctx, stale); err == nil {
		t.Fatal("accepted old receipt")
	}
	d.signal("phone")
	d.call("submit")
	if d.wait().Status != "failed" {
		t.Fatal("accepted invalid certificate")
	}
	d.unchanged()
	d.start()
	d.reveal()
	ch, err = eng.SetChannelEnabled(ctx, api.SetChannelEnabledRequest{ID: ch.ID, ExpectedRevision: ch.Revision, Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	d.signal("phone")
	d.call("submit")
	if d.wait().Status != "failed" {
		t.Fatal("replaced identity without channel access")
	}
	d.unchanged()
	if _, err = eng.SetChannelEnabled(ctx, api.SetChannelEnabledRequest{ID: ch.ID, ExpectedRevision: ch.Revision, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	d.start()
	d.reveal()
	d.call("submit")
	d.unchanged()
	d.signal("phone")
	if d.wait().Status != "succeeded" {
		t.Fatal("valid replacement failed")
	}
	await(t, dir, "link-3")
	if d.saved == d.identityDigest() {
		t.Fatal("successful re-enrollment retained the previous identity")
	}
	if file, err := os.Stat(d.identity); err != nil || file.Mode().Perm()&0077 != 0 {
		t.Fatal("replacement identity must be private")
	}
	commitText(t, ctx, eng, "new-link", "synthetic link check")
	await(t, dir, "sent-3")
	d.selectOperation("relogin")
	t.Log("new identity connected and accepted the publication")
	if os.Getenv("XIAOMI_E2E_EXPIRY") == "1" {
		d.start()
		d.reveal()
		time.Sleep(time.Until(time.UnixMilli(d.call("read").Expires)) + 200*time.Millisecond)
		if d.call("read").Status != "interrupted" {
			t.Fatal("replacement did not expire")
		}
		d.unchanged()
		t.Log("expiry retained the previous identity")
	}
	d.start()
	d.reveal()
	d.signal("phone")
	if err := eng.Close(ctx); err != nil {
		t.Fatal("shutdown during replacement")
	}
	d.unchanged()
	restarted := startWithFailure(t, ctx, dir, "relogin")
	fresh := settingsDriver(t, ctx, restarted, dir, "relogin")
	if fresh.cmd.Subject == d.cmd.Subject {
		t.Fatal("reused subject after restart")
	}
	d.cmd.Method, d.cmd.Request = "submit", rand.Text()
	if _, err := restarted.ManagePlugin(ctx, d.cmd); err == nil {
		t.Fatal("accepted pre-restart receipt")
	}
	await(t, dir, "restored")
	d.unchanged()
	fresh.attempt = d.attempt
	if err := os.WriteFile(filepath.Join(dir, "resume-login"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	fresh.start()
	fresh.reveal()
	fresh.cancel()
	d.unchanged()
	t.Log("restart retained the last completed identity and offered a fresh code")
}

func TestUnusableIdentity(t *testing.T) {
	dir := must(filepath.EvalSymlinks(t.TempDir()))
	private := filepath.Join(dir, "plugin-data", xiaomi.ID)
	if err := os.MkdirAll(private, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(private, "identity.json"), []byte("synthetic-invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	eng := startWithFailure(t, t.Context(), dir, "settings")
	d := settingsDriver(t, t.Context(), eng, dir, "relogin")
	awaitStatus(t, dir, "failed identity_restore invalid_or_unreadable")
	d.start()
	d.reveal()
	d.cancel()
}
