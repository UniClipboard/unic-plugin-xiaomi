package process

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"time"
)

func marked(name string) bool {
	_, err := os.Stat(filepath.Join(os.Getenv("SIM_DIR"), name))
	return err == nil
}

func waitMarker(ctx context.Context, name string) bool {
	for !marked(name) {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Millisecond):
		}
	}
	return true
}

// Hold the HTTP/1.1 write after the TLS handshake. A request queued in a
// buffered writer cannot satisfy this check, even if WroteRequest fired.
type pollConn struct {
	net.Conn
	ctx context.Context
	id  string
}

func (c pollConn) Write(b []byte) (int, error) {
	mark("writing-" + c.id)
	if marked("hold-"+c.id) && !waitMarker(c.ctx, "release-"+c.id) {
		return 0, c.ctx.Err()
	}
	if marked("fail-" + c.id) {
		return 0, io.ErrClosedPipe
	}
	n, err := c.Conn.Write(b)
	if n == len(b) && err == nil && bytes.HasSuffix(b, []byte("\r\n\r\n")) {
		mark("written-" + c.id)
	}
	return n, err
}

// Only the poll uses a real HTTP transport. Route it exclusively to the
// fixture's TLS listener and keep the provider reply pending until approval.
func poll(r *http.Request, id, failure string) (*http.Response, error) {
	ctx := r.Context()
	h2 := marked("http2-" + id)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		check(req.Method == http.MethodGet && req.URL.Query().Get("session") == id &&
			(req.ProtoMajor == 2) == h2 && len(req.TransferEncoding) == 0 && must(io.Copy(io.Discard, req.Body)) == 0)
		mark("received-" + id)
		if !waitMarker(req.Context(), "phone-"+id) {
			return
		}
		data := `{"code":0,"userId":"123","cUserId":"fixture","passToken":"synthetic"}`
		if failure == "poll" || marked("deny-"+id) {
			data = `{"code":1,"description":"never-emit-this"}`
		}
		_, _ = io.WriteString(w, data)
	}))
	srv.EnableHTTP2 = h2
	srv.StartTLS()
	defer srv.Close()
	req := r.Clone(ctx)
	req.URL.Host = srv.Listener.Addr().String()
	tr := srv.Client().Transport.(*http.Transport)
	if h2 {
		// Hold the client between HEADERS and END_STREAM. The server reads
		// through EOF before reporting receipt, independently of this trace.
		req = req.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
			WroteHeaders: func() {
				mark("writing-" + id)
				waitMarker(ctx, "release-"+id)
			},
			WroteRequest: func(info httptrace.WroteRequestInfo) {
				if info.Err == nil {
					mark("written-" + id)
				}
			},
		}))
	} else {
		dialer := tls.Dialer{Config: tr.TLSClientConfig}
		tr.DialTLSContext = func(dialCtx context.Context, network, address string) (net.Conn, error) {
			if marked("hold-dial-" + id) {
				mark("dialing-" + id)
				if !waitMarker(ctx, "release-"+id) {
					return nil, ctx.Err()
				}
			}
			conn, err := dialer.DialContext(dialCtx, network, address)
			if err != nil {
				return nil, err
			}
			return pollConn{conn, ctx, id}, nil
		}
	}
	res, err := tr.RoundTrip(req)
	if ctx.Err() != nil {
		mark("stopped-" + id)
	}
	return res, err
}
