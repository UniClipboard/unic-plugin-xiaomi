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
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/skip2/go-qrcode"
)

const passport = "https://account.xiaomi.com"
const service = "/pass/serviceLogin?sid=miconnect&_json=true"
const path = "/appgateway/miot/miconnect_server/MiconnectService/common/"
const QR = "login.png"

type cloud struct {
	client      http.Client
	secret      []byte
	token, cuid string
}

func (c *cloud) request(ctx context.Context, endpoint string, form url.Values, cookies map[string]string) ([]byte, map[string]string, error) {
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
	res, e := c.client.Do(req)
	if e != nil {
		return nil, nil, invalid
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && !(req.URL.Host == "sts-idm.api.io.mi.com" && res.StatusCode == 302) {
		return nil, nil, invalid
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

func (c *cloud) get(ctx context.Context, u string, cookies map[string]string) (reply, map[string]string, error) {
	b, h, e := c.request(ctx, u, nil, cookies)
	var v reply
	if e != nil || json.Unmarshal([]byte(strings.TrimPrefix(strings.TrimSpace(string(b)), "&&&START&&&")), &v) != nil {
		return v, nil, invalid
	}
	return v, h, nil
}

func accountURL(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Scheme == "https" && u.User == nil && (u.Host == "account.xiaomi.com" || strings.HasSuffix(u.Host, ".account.xiaomi.com"))
}

// Passport mandates SHA-1 for these two legacy request fields.
func passportDigest(s string) string { h := sha1.Sum([]byte(s)); return b64.EncodeToString(h[:]) }

func (c *cloud) login(ctx context.Context, ready func()) (string, error) {
	init, _, e := c.get(ctx, passport+service, nil)
	if e != nil || init.Callback == "" || init.QS == "" {
		return "", invalid
	}
	q := url.Values{"_group": {"DEFAULT"}, "_qrsize": {"240"}, "qs": {init.QS}, "bizDeviceType": {""}, "callback": {init.Callback}, "_hasLogo": {"false"}, "theme": {""}, "_dc": {strconv.FormatInt(time.Now().UnixMilli(), 10)}, "sid": {"miconnect"}}
	session, _, e := c.get(ctx, passport+"/longPolling/loginUrl?"+q.Encode(), nil)
	if e != nil || session.Code == nil || *session.Code != 0 || !accountURL(session.LoginURL) || !accountURL(session.LP) {
		return "", invalid
	}
	png, e := qrcode.Encode(session.LoginURL, qrcode.Medium, 384)
	if e != nil || privateFile(QR, png) != nil {
		return "", invalid
	}
	defer os.Remove(QR)
	ready()
	a, _, e := c.get(ctx, session.LP, nil)
	os.Remove(QR)
	if e != nil || a.Code == nil || *a.Code != 0 || a.UserID == "" || a.PassToken == "" {
		return "", invalid
	}
	user := a.UserID.String()
	device := fmt.Sprintf("wb_%x", random(16))
	l, h, e := c.get(ctx, passport+service+"&_locale=zh_CN&_snsNone=true", map[string]string{"passToken": a.PassToken, "userId": user, "cUserId": a.CUserID, "deviceId": device, "uDevId": passportDigest(user + device), "locale": "zh_CN"})
	if e != nil || l.Nonce == "" || l.SSecurity == "" {
		return "", invalid
	}
	c.cuid = h["cUserId"]
	if c.cuid == "" {
		c.cuid = a.CUserID
	}
	u, e := url.Parse(l.Location)
	if e != nil || u.Scheme != "https" || u.Host != "sts-idm.api.io.mi.com" || u.User != nil || c.cuid == "" {
		return "", invalid
	}
	params := u.Query()
	params.Set("clientSign", passportDigest("nonce="+l.Nonce.String()+"&"+l.SSecurity))
	params.Set("_userIdNeedEncrypt", "true")
	u.RawQuery = params.Encode()
	_, h, e = c.request(ctx, u.String(), nil, nil)
	if e != nil {
		return "", invalid
	}
	for _, k := range []string{c.cuid + "_serviceToken", "miconnect_serviceToken", "serviceToken"} {
		if h[k] != "" {
			c.token = h[k]
			break
		}
	}
	c.secret, e = b64.DecodeString(l.SSecurity)
	if e != nil || len(c.secret) < 16 || c.token == "" {
		return "", invalid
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
	b, _, e := c.request(ctx, "https://idm.api.io.mi.com/app"+path+method, form, map[string]string{"serviceToken": c.token, "cUserId": c.cuid})
	if e != nil {
		return nil, invalid
	}
	record, e := b64.DecodeString(strings.TrimSpace(string(b)))
	if e != nil {
		return nil, invalid
	}
	plain, e := box.Open(nil, nil, record, nil)
	var result struct {
		Code   *int
		Result struct{ Cert string }
	}
	if e != nil || json.Unmarshal(plain, &result) != nil || result.Code == nil || *result.Code != 0 || result.Result.Cert == "" {
		return nil, invalid
	}
	return []byte(result.Result.Cert), nil
}

func Enroll(ctx context.Context, ready func()) (*Identity, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	c := cloud{client: http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	user, e := c.login(ctx, ready)
	if e != nil {
		return nil, invalid
	}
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
	i.CA, e = c.cert(ctx, "lv2Cert", struct{}{})
	if e != nil {
		return nil, invalid
	}
	i.Leaf, e = c.cert(ctx, "lyra/getCert", map[string]any{"did": i.DID, "deviceType": 14, "csr": string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), "uniDid": i.UUID, "preDid": "", "preUid": 0})
	if e != nil || i.validate() != nil || i.save() != nil {
		return nil, invalid
	}
	return i, nil
}
