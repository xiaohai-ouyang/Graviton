package telecom

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"graviton/internal/cred"
)

func generateTestRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	return key
}

func decryptChunkedPacket(t *testing.T, priv *rsa.PrivateKey, body []byte) map[string]any {
	t.Helper()
	var env map[string]string
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(env["data"])
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	blockSize := priv.Size()
	if len(raw) == 0 || len(raw)%blockSize != 0 {
		t.Fatalf("unexpected ciphertext length %d (block=%d)", len(raw), blockSize)
	}
	var plain []byte
	for i := 0; i < len(raw); i += blockSize {
		chunk, err := rsa.DecryptPKCS1v15(rand.Reader, priv, raw[i:i+blockSize])
		if err != nil {
			t.Fatalf("rsa decrypt chunk %d: %v", i/blockSize, err)
		}
		plain = append(plain, chunk...)
	}
	var decoded map[string]any
	if err := json.Unmarshal(plain, &decoded); err != nil {
		t.Fatalf("unmarshal plaintext json %q: %v", string(plain), err)
	}
	return decoded
}

func TestBroadnetEncodeRequestSignatureAndChunkedRSA(t *testing.T) {
	priv := generateTestRSAKey(t)
	adapter := NewBroadnetAdapter(nil, "https://example.invalid/", &priv.PublicKey)

	headers, packet, err := adapter.encodeRequest(
		map[string]any{"accessNum": "19200001234"},
		"sess-abc-123",
		1765324800000,
	)
	if err != nil {
		t.Fatalf("encodeRequest: %v", err)
	}

	// Verify exact Access MD5 signature against canonical sorted key=value string.
	expectedCanonical := "accessNum=19200001234&appSign=28d64596131187ece3d44c8a79d39cd2&channelId=cd_20220516_503441&sessionId=sess-abc-123&tfChannelId=1007&timestamp=1765324800000&v=2.3.3&vCode=233"
	sum := md5.Sum([]byte(expectedCanonical))
	expectedAccess := hex.EncodeToString(sum[:])
	if got := headers.Get("Access"); got != expectedAccess {
		t.Fatalf("Access header mismatch:\ngot:  %s\nwant: %s", got, expectedAccess)
	}
	if got := headers.Get("User-Agent"); got != broadnetUserAgent {
		t.Fatalf("unexpected User-Agent: %s", got)
	}

	// Decrypt chunked RSA payload and confirm all fields round-trip cleanly.
	decoded := decryptChunkedPacket(t, priv, packet)
	if decoded["accessNum"] != "19200001234" || decoded["sessionId"] != "sess-abc-123" {
		t.Fatalf("unexpected decrypted payload: %+v", decoded)
	}
	if decoded["vCode"] != float64(233) {
		t.Fatalf("expected numeric vCode 233, got %#v", decoded["vCode"])
	}
}

func TestBroadnetFullFlowAndOptionalDegradation(t *testing.T) {
	priv := generateTestRSAKey(t)
	failBill := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body []byte
		buf := make([]byte, 64*1024)
		n, _ := r.Body.Read(buf)
		body = buf[:n]
		params := decryptChunkedPacket(t, priv, body)

		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/login/getVerifyCode":
			if params["recieveNum"] != "19200001234" {
				t.Errorf("unexpected recieveNum: %v", params["recieveNum"])
			}
			_, _ = w.Write([]byte(`{"status":"000000","data":{"respCode":"0000"}}`))
		case "/api/login/gwLogin":
			if params["loginPassWord"] != "654321" {
				_, _ = w.Write([]byte(`{"status":"100001","msg":"bad code"}`))
				return
			}
			_, _ = w.Write([]byte(`{"status":"000000","data":{"sessionId":"sid-xyz","loginPhone":"19200001234"}}`))
		case "/api/busi/qryUserInfo":
			if params["sessionId"] == "expired-sid" {
				_, _ = w.Write([]byte(`{"status":"701","msg":"expired"}`))
				return
			}
			_, _ = w.Write([]byte(`{
				"status":"000000",
				"data":{
					"respCode":"0000",
					"userData":{
						"flow":"20971520",
						"flowAll":"31457280",
						"flowUserd":"10485760",
						"voice":"120",
						"voiceAll":"200",
						"voiceUsed":"80",
						"fee":"4567",
						"packName":"广电惠民套餐",
						"openDate":"2024-03-15T10:00:00",
						"userLevel":{"userLevel":"4"}
					}
				}
			}`))
		case "/api/busi/qryBillInfo":
			if failBill {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{
				"status":"000000",
				"data":{
					"balance":"45.67",
					"contentList":[
						{"title":"账户余额","list":[{"name":"现金余额","value":"40.50"}]},
						{"title":"当月消费","list":[{"name":"消费合计","value":"29.00"}]},
						{"title":"当月入账","list":[{"name":"缴费金额","value":"50.00"}]}
					]
				}
			}`))
		case "/api/busi/qryUserRes":
			_, _ = w.Write([]byte(`{
				"status":"000000",
				"data":{
					"intfResultBean":{
						"userResList":[
							{"busiType":"5","discntName":"国内通用流量","busiTypeDesc":"通用","highFee":"20971520","addupValue":"5242880","balance":"15728640","endTime":"2026-12-31"},
							{"busiType":"5","discntName":"上月结转流量","busiTypeDesc":"结转","highFee":"10485760","addupValue":"5242880","balance":"5242880","endTime":"2026-12-31"},
							{"busiType":"1","itemName":"全国语音","busiTypeDesc":"语音","highFee":"200","addupValue":"80","balance":"120","endTime":"2026-12-31"},
							{"busiType":"2","itemName":"短信包","busiTypeDesc":"短信","highFee":"50","addupValue":"10","balance":"40"}
						]
					}
				}
			}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	adapter := NewBroadnetAdapter(srv.Client(), srv.URL, &priv.PublicKey)
	adapter.now = func() time.Time { return time.Date(2026, 12, 29, 8, 0, 0, 0, time.UTC) }
	ctx := context.Background()

	if err := adapter.RequestSMS(ctx, "19200001234"); err != nil {
		t.Fatalf("RequestSMS: %v", err)
	}

	if _, err := adapter.LoginSMS(ctx, "19200001234", "000000"); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("expected ErrInvalidCode, got %v", err)
	}

	credPayload, err := adapter.LoginSMS(ctx, "19200001234", "654321")
	if err != nil {
		t.Fatalf("LoginSMS: %v", err)
	}
	if credPayload.SessionID != "sid-xyz" {
		t.Fatalf("unexpected sessionId: %s", credPayload.SessionID)
	}

	snap, err := adapter.FetchUsage(ctx, "19200001234", credPayload, true, true)
	if err != nil {
		t.Fatalf("FetchUsage: %v", err)
	}
	if snap.PackageName != "广电惠民套餐" {
		t.Fatalf("unexpected package: %s", snap.PackageName)
	}
	if snap.DataRemainingGiB == nil || math.Abs(*snap.DataRemainingGiB-20.0) > 1e-6 {
		t.Fatalf("expected 20 GiB remaining, got %v", snap.DataRemainingGiB)
	}
	if snap.BalanceCNY == nil || math.Abs(*snap.BalanceCNY-45.67) > 1e-6 {
		t.Fatalf("expected balance 45.67 from fee cents, got %v", snap.BalanceCNY)
	}
	if snap.ActivatedOn != "2024-03-15" {
		t.Fatalf("unexpected activatedOn: %s", snap.ActivatedOn)
	}
	if snap.CustomerStars == nil || *snap.CustomerStars != 4 {
		t.Fatalf("unexpected customerStars: %v", snap.CustomerStars)
	}
	if snap.Bill == nil || snap.Bill.MonthlySpend == nil || *snap.Bill.MonthlySpend != 29.0 {
		t.Fatalf("unexpected bill: %+v", snap.Bill)
	}
	if snap.Resources == nil || len(snap.Resources.Allowances) != 4 {
		t.Fatalf("expected 4 allowances, got %+v", snap.Resources)
	}
	if snap.Resources.RolloverRemainingGiB == nil || math.Abs(*snap.Resources.RolloverRemainingGiB-5.0) > 1e-6 {
		t.Fatalf("expected 5 GiB rollover, got %v", snap.Resources.RolloverRemainingGiB)
	}
	if len(snap.Unavailable) != 0 {
		t.Fatalf("expected no unavailable details, got %v", snap.Unavailable)
	}

	// Verify optional bill endpoint degradation does not fail core usage.
	failBill = true
	degraded, err := adapter.FetchUsage(ctx, "19200001234", credPayload, true, true)
	if err != nil {
		t.Fatalf("FetchUsage degraded should succeed: %v", err)
	}
	if degraded.Bill != nil {
		t.Fatalf("expected nil bill on degraded response")
	}
	if len(degraded.Unavailable) != 1 || degraded.Unavailable[0] != "bill" {
		t.Fatalf("expected unavailable=[bill], got %v", degraded.Unavailable)
	}
	if degraded.Resources == nil || len(degraded.Resources.Allowances) != 4 {
		t.Fatalf("expected resources still populated when bill fails")
	}

	// Verify status 701 maps to ErrAuthExpired.
	_, err = adapter.FetchUsage(ctx, "19200001234", &cred.TelecomCredentialPayload{
		Carrier:   CarrierBroadnet,
		SessionID: "expired-sid",
	}, false, false)
	if !errors.Is(err, ErrAuthExpired) {
		t.Fatalf("expected ErrAuthExpired for status 701, got %v", err)
	}
}
