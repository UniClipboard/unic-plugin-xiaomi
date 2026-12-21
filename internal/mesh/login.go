package mesh

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const passport = "https://account.xiaomi.com"
const service = "/pass/serviceLogin?sid=miconnect&_json=true"
const path = "/appgateway/miot/miconnect_server/MiconnectService/common/"

type cloud struct {
	status      *Status
	client      http.Client
	secret      []byte
	token, cuid string
}

func (c *cloud) request(ctx context.Context, endpoint string, form url.Values, cookies map[string]string, written func()) ([]byte, map[string]string, error) {
	method := "GET"
	agent := "HyperConnect/1.0"
	if form != nil {
		method = "POST"
		agent = "IDM"
	}
	req, e := http.NewRequestWithContext(ctx, method, endpoint, strings.NewReader(form.Encode()))
	if e != nil {
		return nil, nil, invalid
	}
	req.Header.Set("User-Agent", agent)
	for k, v := range cookies {
		if v != "" {
			cookie := &http.Cookie{Name: k, Value: v}
			if cookie.Valid() != nil {
				return nil, nil, invalid
			}
			req.AddCookie(cookie)
		}
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-XIAOMI-PROTOCAL-FLAG", "PROTOCAL-HTTPS")
		req.Header.Set("MIOT-ENCRYPT-ALGORITHM", "ENCRYPT-AES")
		req.Header.Set("SHA-ALGORITHM", "HASH-SHA256")
	}
	if written != nil {
		// A bodyless HTTP/1.1 GET can fire WroteRequest before the final
		// buffered flush. An empty identity stream makes net/http flush the
		// headers first, without adding a body or chunk framing on the wire.
		req.Body = io.NopCloser(http.NoBody)
		req.GetBody = nil
		req.TransferEncoding = []string{"identity"}
		publish := sync.OnceFunc(written)
		trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				publish()
			}
		}}
		req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
	}
	res, e := c.client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return nil, nil, reason("timeout")
		}
		return nil, nil, reason("transport")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && !(req.URL.Host == "sts-idm.api.io.mi.com" && res.StatusCode == 302) {
		return nil, nil, reason("http_" + strconv.Itoa(res.StatusCode))
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if e != nil || len(b) >= 1<<20 {
		return nil, nil, invalid
	}
	out := map[string]string{}
	for _, v := range res.Cookies() {
		out[v.Name] = v.Value
	}
	return b, out, nil
}

type reply struct {
	Callback, QS, LoginURL, LP, PassToken, CUserID, Location, SSecurity string
	UserID, Nonce                                                       json.Number
	Code                                                                *int
}

func (c *cloud) get(ctx context.Context, u string, cookies map[string]string, written func()) (reply, map[string]string, error) {
	b, h, e := c.request(ctx, u, nil, cookies, written)
	var v reply
	if e != nil {
		return v, nil, e
	}
	if json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(string(b)), "&&&START&&&")), &v) != nil {
		return v, nil, reason("json")
	}
	return v, h, nil
}

func accountURL(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.User == nil && (u.Host == "account.xiaomi.com" || strings.HasSuffix(u.Host, ".account.xiaomi.com"))
}

// Passport mandates SHA-1 for these two legacy request fields.
func passportDigest(s string) string { h := sha1.Sum([]byte(s)); return b64.EncodeToString(h[:]) }

func (c *cloud) login(ctx context.Context, display func(string), ack <-chan struct{}) (string, error) {
	c.status.Set("qr_init")
	init, _, e := c.get(ctx, passport+service, nil, nil)
	if e != nil {
		return "", e
	}
	if init.Callback == "" || init.QS == "" {
		return "", invalid
	}
	q := url.Values{"_group": {"DEFAULT"}, "_qrsize": {"240"}, "qs": {init.QS}, "bizDeviceType": {""}, "callback": {init.Callback}, "_hasLogo": {"false"}, "theme": {""}, "_dc": {strconv.FormatInt(time.Now().UnixMilli(), 10)}, "sid": {"miconnect"}}
	c.status.Set("qr_create")
	session, _, e := c.get(ctx, passport+"/longPolling/loginUrl?"+q.Encode(), nil, nil)
	if e != nil {
		return "", e
	}
	if session.Code == nil || *session.Code != 0 || len(session.LoginURL) > 2048 || !accountURL(session.LoginURL) || !accountURL(session.LP) {
		return "", invalid
	}
	c.status.Set("waiting_for_scan")
	a, _, e := c.get(ctx, session.LP, nil, func() { display(session.LoginURL) })
	c.status.Set("qr_confirm")
	if e != nil {
		return "", e
	}
	if a.Code == nil || *a.Code != 0 {
		return "", reason("rejected")
	}
	if a.UserID == "" || a.PassToken == "" {
		return "", reason("missing_fields")
	}
	// A phone approval and a host acknowledgement may arrive in either order.
	// Keep the reply in memory until the same attempt has both.
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-ack:
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	user := a.UserID.String()
	device := fmt.Sprintf("wb_%x", random(16))
	c.status.Set("service_login")
	l, h, e := c.get(ctx, passport+service+"&_locale=zh_CN&_snsNone=true", map[string]string{"passToken": a.PassToken, "userId": user, "cUserId": a.CUserID, "deviceId": device, "uDevId": passportDigest(user + device), "locale": "zh_CN"}, nil)
	if e != nil {
		return "", e
	}
	if l.Code != nil && *l.Code != 0 {
		return "", reason("rejected")
	}
	if l.Nonce == "" || l.SSecurity == "" {
		return "", reason("missing_fields")
	}
	c.cuid = h["cUserId"]
	if c.cuid == "" {
		c.cuid = a.CUserID
	}
	u, e := url.Parse(l.Location)
	if e != nil || u.Scheme != "https" || u.Host != "sts-idm.api.io.mi.com" || u.User != nil {
		return "", reason("redirect")
	}
	if c.cuid == "" {
		return "", reason("missing_account_cookie")
	}
	params := u.Query()
	params.Set("clientSign", passportDigest("nonce="+l.Nonce.String()+"&"+l.SSecurity))
	params.Set("_userIdNeedEncrypt", "true")
	u.RawQuery = params.Encode()
	c.status.Set("service_token")
	_, h, e = c.request(ctx, u.String(), nil, nil, nil)
	if e != nil {
		return "", e
	}
	for _, k := range []string{c.cuid + "_serviceToken", "miconnect_serviceToken", "serviceToken"} {
		if h[k] != "" {
			c.token = h[k]
			break
		}
	}
	c.secret, e = b64.DecodeString(l.SSecurity)
	if c.token == "" {
		return "", reason("missing_token")
	}
	if e != nil || len(c.secret) < 16 {
		return "", reason("invalid_secret")
	}
	return user, nil
}

func (c *cloud) cert(ctx context.Context, method string, payload any) ([]byte, error) {
	nonce := binary.BigEndian.AppendUint32(random(8), uint32(time.Now().Unix()/60))
	key := hash(append(c.secret, nonce...))
	box := gcm(key)
	body, e := json.Marshal(payload)
	if e != nil {
		return nil, invalid
	}
	data := b64.EncodeToString(box.Seal(nil, nil, body, nil))
	salt := rand.Text()[:10]
	sig := hash([]byte("POST&" + path + method + "&data=" + data + "&rc4_hash__=" + salt + "&" + b64.EncodeToString(key)))
	form := url.Values{"_nonce": {b64.EncodeToString(nonce)}, "data": {data}, "rc4_hash__": {salt}, "signature": {b64.EncodeToString(sig)}}
	b, _, e := c.request(ctx, "https://idm.api.io.mi.com/app"+path+method, form, map[string]string{"serviceToken": c.token, "cUserId": c.cuid}, nil)
	if e != nil {
		return nil, e
	}
	record, e := b64.DecodeString(strings.TrimSpace(string(b)))
	if e != nil {
		return nil, reason("base64")
	}
	plain, e := box.Open(nil, nil, record, nil)
	var result struct {
		Code   *int
		Result struct{ Cert string }
	}
	if e != nil {
		return nil, reason("decrypt")
	}
	if json.Unmarshal(plain, &result) != nil || result.Code == nil {
		return nil, reason("json")
	}
	if *result.Code != 0 {
		return nil, reason("rejected")
	}
	if result.Result.Cert == "" {
		return nil, reason("missing_certificate")
	}
	return []byte(result.Result.Cert), nil
}

func Enroll(ctx context.Context, status *Status, display func(string), ack <-chan struct{}) (identity *Identity, err error) {
	defer func() {
		if err != nil {
			status.Fail(err)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	c := cloud{status: status, client: http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	user, e := c.login(ctx, display, ack)
	if e != nil {
		return nil, e
	}
	status.Set("device_key")
	k, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return nil, invalid
	}
	i := &Identity{User: user, DID: raw.EncodeToString(random(6)), UUID: uuid.NewString()}
	i.Key, e = x509.MarshalECPrivateKey(k)
	if e != nil {
		return nil, invalid
	}
	der, e := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: subject(user, i.DID, "14")}}, k)
	if e != nil {
		return nil, invalid
	}
	status.Set("ca_request")
	i.CA, e = c.cert(ctx, "lv2Cert", struct{}{})
	if e != nil {
		return nil, e
	}
	status.Set("certificate_request")
	i.Leaf, e = c.cert(ctx, "lyra/getCert", map[string]any{"did": i.DID, "deviceType": 14, "csr": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), "uniDid": i.UUID, "preDid": "", "preUid": 0})
	if e != nil {
		return nil, e
	}
	status.Set("identity_verify")
	if e = i.validate(); e != nil {
		return nil, e
	}
	return i, nil
}
