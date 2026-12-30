package telecom

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"graviton/internal/storage"

	"github.com/stretchr/testify/require"
)

func TestMobileSMSLogin(t *testing.T) {
	const phone, otherPhone, imageCode = "13800001234", "13800005678", "a7b2"
	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)
	store := newMemoryCredStore()
	svc := NewService(sm, store)
	a := svc.adapters[CarrierMobile].(*smsCookieAdapter)
	a.client = newCarrierClient()
	sent := 0
	var loginSteps []string
	a.client.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		header := http.Header{}
		body := ""
		if req.URL.Host == "login.10086.cn" {
			loginSteps = append(loginSteps, req.Method+" "+req.URL.Path)
			if req.URL.Path != "/login.html" {
				require.Equal(t, "challenge=one", req.Header.Get("Cookie"))
			}
		}
		checkEncrypted := func(field, plain string) {
			require.NotEmpty(t, req.PostFormValue(field))
			require.NotEqual(t, plain, req.PostFormValue(field))
		}
		switch req.URL.Path {
		case "/login.html":
			header.Add("Set-Cookie", "challenge=one; Path=/; Secure")
		case "/captchazh.htm":
			require.Equal(t, "12", req.URL.Query().Get("type"))
			require.NotEmpty(t, req.URL.Query().Get("timestamp"))
			header.Set("Content-Type", "image/png")
			body = "\x89PNG\r\n\x1a\n"
		case "/verifyCaptcha.htm":
			require.Equal(t, imageCode, req.PostFormValue("inputCode"))
			body = `{"resultCode":0}`
		case "/chkNumberAction.action":
			checkEncrypted("userName", phone)
			require.Equal(t, "12003", req.PostFormValue("channelID"))
			body = "true"
		case "/loadToken.action":
			checkEncrypted("userName", phone)
			body = `{"result":"request-token"}`
		case "/sendRandomCodeAction.action":
			sent++
			require.Equal(t, "request-token", req.Header.Get("Xa-before"))
			checkEncrypted("userName", phone)
			checkEncrypted("inputCode", imageCode)
			require.Equal(t, "01", req.PostFormValue("type"))
			require.Equal(t, "12003", req.PostFormValue("channelID"))
			body = "0"
		case "/login.htm":
			require.Equal(t, imageCode, req.PostFormValue("inputCode"))
			checkEncrypted("password", "123456")
			body = `{"result":"0","assertAcceptURL":"https://shop.10086.cn/sso","artifact":"one-time"}`
		case "/sso":
			require.Equal(t, "shop.10086.cn", req.URL.Host)
			require.Equal(t, "one-time", req.URL.Query().Get("artifact"))
			require.Empty(t, req.Header.Get("Cookie"))
			header.Add("Set-Cookie", "session=valid; Path=/; HttpOnly; Secure")
		case "/i/v1/auth/loginfo":
			require.Equal(t, "session=valid", req.Header.Get("Cookie"))
			body = `{"retCode":"000000","data":{"loginValue":"138****1234"}}`
		case "/i/v1/fee/planbal/" + phone:
			body = `{"retCode":"000000","data":[{"resInfos":[{"resCode":"04","unit":"04","balMeal":512}]}]}`
		case "/i/v1/busi/plan/" + phone, "/i/v1/fee/real/" + phone:
			body = `{"retCode":"500000"}`
		default:
			t.Fatalf("unexpected request: %s", req.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	captcha, err := svc.GetChinaMobileSMSCaptcha(phone)
	require.NoError(t, err)
	require.NotEmpty(t, captcha.ID)
	require.NotEmpty(t, captcha.Image)
	require.Zero(t, svc.GetSMSCooldownRemaining(CarrierMobile, phone))
	_, err = svc.RequestChinaMobileSMSCode(otherPhone, captcha.ID, imageCode)
	require.Error(t, err)
	require.Zero(t, sent)
	require.Zero(t, svc.GetSMSCooldownRemaining(CarrierMobile, otherPhone))
	_, err = svc.RequestChinaMobileSMSCode(phone, captcha.ID, imageCode)
	require.NoError(t, err)
	_, err = svc.RequestChinaMobileSMSCode(phone, captcha.ID, imageCode)
	require.ErrorContains(t, err, "[SMS_COOLDOWN]")
	require.Equal(t, 1, sent)
	_, err = svc.LoginWithSMS(CarrierMobile, "", otherPhone, "123456", "")
	require.ErrorContains(t, err, "[INVALID_CODE]")
	account, err := svc.LoginWithSMS(CarrierMobile, "", phone, "123456", "")
	require.NoError(t, err)
	require.Equal(t, []string{
		"GET /login.html", "GET /captchazh.htm", "POST /verifyCaptcha.htm",
		"POST /chkNumberAction.action", "POST /loadToken.action", "POST /sendRandomCodeAction.action",
		"POST /login.htm",
	}, loginSteps)
	require.Equal(t, new(0.5), account.Usage.DataRemainingGiB)
	require.Equal(t, []string{"bill"}, account.Usage.Unavailable)
	secret, err := store.Read(account.ID)
	require.NoError(t, err)
	require.Equal(t, "session=valid", secret.Cookie)
	require.ErrorIs(t, mobileVisit(t.Context(), a.client, "https://shop.10086.cn.example.org/sso"), ErrProtocolError)
}

func TestImportedSessionValidatedBeforeSaving(t *testing.T) {
	const phone = "13000001234"
	dir := t.TempDir()
	sm, err := storage.NewStorageManager(dir)
	require.NoError(t, err)
	store := newMemoryCredStore()
	svc := NewService(sm, store)
	a := svc.adapters[CarrierUnicom].(*smsCookieAdapter)
	expired := false
	a.client = mockClient(func(req *http.Request) string {
		if expired {
			return "999999"
		}
		if req.Header.Get("Cookie") != "session=old-secret" {
			return `{"code":"0000","mobile":"130****1234","message":"bad-secret"}`
		}
		return `{"code":"0000","mobile":"130****1234","resources":[{"type":"flow","remainResource":1024}]}`
	})
	account, err := svc.LoginWithCredential(CarrierUnicom, "", phone, "Cookie: session=old-secret", "")
	require.NoError(t, err)
	require.NotEmpty(t, account.Usage.LastRefreshedAt)
	_, err = svc.LoginWithCredential(CarrierUnicom, "", phone, "session=bad-secret", account.ID)
	require.ErrorContains(t, err, "[CARRIER_PROTOCOL_ERROR]")
	require.NotContains(t, err.Error(), "bad-secret")
	payload, err := store.Read(account.ID)
	require.NoError(t, err)
	require.Equal(t, "session=old-secret", payload.Cookie)
	expired = true
	_, err = svc.RefreshAccount(account.ID)
	require.ErrorContains(t, err, "[AUTH_EXPIRED]")
	accounts, err := svc.ListAccounts()
	require.NoError(t, err)
	require.Len(t, accounts, 1)
	require.True(t, accounts[0].Usage.AuthInvalid)
	require.Equal(t, new(1.0), accounts[0].Usage.DataRemainingGiB)
	projected, err := json.Marshal(accounts)
	require.NoError(t, err)
	persisted, err := os.ReadFile(filepath.Join(dir, storage.TelecomAccountsFileName))
	require.NoError(t, err)
	require.NotContains(t, string(projected)+string(persisted), "-secret")
}
