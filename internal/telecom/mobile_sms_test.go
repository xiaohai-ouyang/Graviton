package telecom

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"graviton/internal/storage"

	"github.com/stretchr/testify/require"
)

func TestMobileSMSFailuresAndCooldown(t *testing.T) {
	const phone = "13800001234"
	for _, tc := range []struct {
		name, path, body, code string
		httpStatus             int
		keepCooldown           bool
	}{
		{"wrong image code", "/verifyCaptcha.htm", `{"resultCode":1}`, "SMS_CAPTCHA_REJECTED", 200, false},
		{"not mobile", "/chkNumberAction.action", "false", "INVALID_PHONE", 200, false},
		{"invalid token response", "/loadToken.action", `{"rspCode":"2010","desc":"private text"}`, "CARRIER_REJECTED", 200, false},
		{"limited before sending", "/loadToken.action", "", "SMS_RATE_LIMITED", 429, true},
		{"wrong number", "/sendRandomCodeAction.action", `"4005"`, "INVALID_PHONE", 200, false},
		{"rejected", "/sendRandomCodeAction.action", "6", "CARRIER_REJECTED", 200, false},
		{"limit reached", "/sendRandomCodeAction.action", "2", "SMS_LIMIT_REACHED", 200, true},
		{"rate limited", "/sendRandomCodeAction.action", `{"rspCode":"0000","result":"3"}`, "SMS_RATE_LIMITED", 200, true},
		{"unknown response", "/sendRandomCodeAction.action", `{"error":"private text"}`, "CARRIER_PROTOCOL_ERROR", 200, true},
		{"delivery uncertain", "/sendRandomCodeAction.action", "", "CARRIER_NETWORK_ERROR", 504, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sm, err := storage.NewStorageManager(t.TempDir())
			require.NoError(t, err)
			svc := NewService(sm, newMemoryCredStore())
			a := svc.adapters[CarrierMobile].(*smsCookieAdapter)
			var sends int
			a.client = newCarrierClient()
			a.client.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
				path := req.URL.Path
				if path == "/sendRandomCodeAction.action" {
					sends++
				}
				status := 200
				var body string
				switch path {
				case tc.path:
					status, body = tc.httpStatus, tc.body
				case "/login.html":
				case "/captchazh.htm":
					body = "GIF89a"
				case "/verifyCaptcha.htm":
					body = `{"resultCode":"0"}`
				case "/chkNumberAction.action":
					body = "true"
				case "/loadToken.action":
					body = `{"rspCode":"0000","result":{"token":"private-token"}}`
				default:
					t.Fatalf("unexpected request %s", path)
				}
				return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			p, err := svc.GetChinaMobileSMSCaptcha(phone)
			require.NoError(t, err)
			_, err = svc.RequestChinaMobileSMSCode(phone, p.ID, "图形码")
			require.ErrorContains(t, err, "["+tc.code+"]")
			require.NotContains(t, err.Error(), "private")
			require.Equal(t, tc.keepCooldown, svc.GetSMSCooldownRemaining(CarrierMobile, phone) > 0)
			_, awaitingSMS := a.pending.Load(phone)
			require.Equal(t, tc.httpStatus == 504 || tc.code == "CARRIER_PROTOCOL_ERROR", awaitingSMS)
			if tc.path == "/sendRandomCodeAction.action" {
				require.Equal(t, 1, sends)
			} else {
				require.Zero(t, sends)
			}
			if !tc.keepCooldown {
				_, err = svc.RequestChinaMobileSMSCode(phone, p.ID, "图形码")
				require.ErrorContains(t, err, "[SMS_CAPTCHA_EXPIRED]")
			}
		})
	}
}

func TestMobileSMSSuccessFormats(t *testing.T) {
	for _, response := range []string{"0", `"0"`, `"succeed"`, `{"rspCode":"0000"}`, `{"code":0}`} {
		require.NoError(t, mobileSMSResult([]byte(response)))
	}
}
