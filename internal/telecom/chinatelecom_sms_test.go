package telecom

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"graviton/internal/cred"
	"graviton/internal/storage"

	"github.com/stretchr/testify/require"
)

func TestChinaTelecomSMSLogin(t *testing.T) {
	const phone = "18900001234"
	const challenge = `{"responseData":{"resultCode":"122001"}}`
	const png = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	for _, step := range []string{"direct", "getLoginRandomCode", "userLoginNormal"} {
		t.Run(step, func(t *testing.T) {
			sm, err := storage.NewStorageManager(t.TempDir())
			require.NoError(t, err)
			store := newMemoryCredStore()
			svc := NewService(sm, store)
			a := svc.adapters[CarrierTelecom].(*chinaTelecomAdapter)
			var device string
			var sent, queries, verified int
			a.client = mockClient(func(req *http.Request) string {
				var body map[string]any
				require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
				header := object(body["headerInfos"])
				fields := object(object(body["content"])["fieldData"])
				op := anyToString(header["code"])
				if op == "qryImportantData" {
					queries++
					require.Equal(t, "appfuwu.189.cn:9021", req.URL.Host)
					require.Equal(t, "test-session", header["token"])
					require.NotContains(t, fields, "authentication")
					return `{"responseData":{"resultCode":"0000","data":{"flowInfo":{"commonFlow":{"balance":1048576}}}}}`
				}
				require.Equal(t, "appgologin.189.cn:9031", req.URL.Host)
				require.Equal(t, "/login/client/"+op, req.URL.Path)
				if op == step && verified == 0 {
					return challenge
				}
				switch op {
				case "getLoginRandomCode":
					sent++
					device = anyToString(fields["deviceUid"])
					require.NotEmpty(t, device)
					require.Equal(t, "55", fields["scene"])
					require.Equal(t, ctDigits(phone), fields["phoneNum"])
					if step == op {
						require.Equal(t, "approved", fields["signSignatureString"])
						require.Equal(t, "test-key", fields["key"])
					}
					return `{"responseData":{"resultCode":"0000","data":{"smsId":"sms-1"}}}`
				case "getSliderVerificationPicture":
					return fmt.Sprintf(`{"responseData":{"resultCode":"0000","data":{"key":"test-key","extra":"MDEyMzQ1Njc4OWFiY2RlZg==","backgroundImg":"%s","sliderImg":"%s"}}}`, png, png)
				case "verificationSliderPicture":
					verified++
					require.Equal(t, "test-key", fields["key"])
					require.NotEmpty(t, fields["slidingTrack"])
					return `{"responseData":{"resultCode":"0000","data":{"signSignatureString":"approved"}}}`
				case "userLoginNormal":
					require.Equal(t, device, ctDigits(anyToString(fields["deviceUid"])))
					require.Equal(t, "2", fields["loginType"])
					require.Equal(t, base64.StdEncoding.EncodeToString([]byte(ctDigits("123456"))), fields["authentication"])
					require.NotEmpty(t, fields["loginAuthCipherAsymmertric"])
					if step != "direct" {
						require.Equal(t, "approved", fields["signSignatureString"])
					}
					return `{"responseData":{"resultCode":"0000","data":{"loginSuccessResult":{"token":"test-session","provinceCode":"42","cityCode":"88","phoneNbr":"189****1234"}}}}`
				default:
					t.Fatalf("unexpected request: %s", req.URL.Path)
					return ""
				}
			})
			completePuzzle := func() {
				t.Helper()
				p, err := svc.GetChinaTelecomSMSPuzzle(phone)
				require.NoError(t, err)
				require.Equal(t, "data:image/png;base64,"+png, p.Background)
				public, err := json.Marshal(p)
				require.NoError(t, err)
				require.NotContains(t, string(public), "test-key")
				require.NotContains(t, string(public), "MDEyMzQ1Njc4OWFiY2RlZg==")
				points := []SliderPoint{{TimeMs: 1000}, {Position: 0.5, X: 100, Y: 20, TimeMs: 1500}}
				require.ErrorContains(t, svc.VerifyChinaTelecomSMSPuzzle("18900005678", p.ID, points), "[SMS_PUZZLE_EXPIRED]")
				require.ErrorContains(t, svc.VerifyChinaTelecomSMSPuzzle(phone, p.ID, nil), "[SMS_PUZZLE_REJECTED]")
				require.NoError(t, svc.VerifyChinaTelecomSMSPuzzle(phone, p.ID, points))
				require.ErrorContains(t, svc.VerifyChinaTelecomSMSPuzzle(phone, p.ID, points), "[SMS_PUZZLE_EXPIRED]")
				require.Equal(t, 1, verified)
			}
			_, err = svc.RequestSMSCode(CarrierTelecom, phone)
			if step == "getLoginRandomCode" {
				require.ErrorContains(t, err, "[SMS_PUZZLE_REQUIRED]")
				require.Zero(t, svc.GetSMSCooldownRemaining(CarrierTelecom, phone))
				completePuzzle()
				require.Zero(t, sent)
				_, err = svc.RequestSMSCode(CarrierTelecom, phone)
			}
			require.NoError(t, err)
			_, err = svc.RequestSMSCode(CarrierTelecom, phone)
			require.ErrorContains(t, err, "[SMS_COOLDOWN]")
			account, err := svc.LoginWithSMS(CarrierTelecom, "", phone, "123456", "")
			if step == "userLoginNormal" {
				require.ErrorContains(t, err, "[SMS_PUZZLE_REQUIRED]")
				completePuzzle()
				account, err = svc.LoginWithSMS(CarrierTelecom, "", phone, "123456", "")
			}
			require.NoError(t, err)
			require.Nil(t, a.attempt(phone))
			require.Equal(t, new(1.0), account.Usage.DataRemainingGiB)
			payload, err := store.Read(account.ID)
			require.NoError(t, err)
			require.Equal(t, &cred.TelecomCredentialPayload{Carrier: CarrierTelecom, Token: "test-session", ProvinceCode: "42", CityCode: "88"}, payload)
			_, err = svc.RefreshAccount(account.ID)
			require.NoError(t, err)
			require.Equal(t, 1, sent)
			require.Equal(t, 2, queries)
		})
	}
}

func TestChinaTelecomSMSRetry(t *testing.T) {
	const phone = "18900001234"
	sm, err := storage.NewStorageManager(t.TempDir())
	require.NoError(t, err)
	svc := NewService(sm, newMemoryCredStore())
	a := svc.adapters[CarrierTelecom].(*chinaTelecomAdapter)
	// Re-sending must invalidate any older challenge and its proof.
	previous := &ctSMSAttempt{deviceID: "test-device", sent: true, key: "old-key", sign: "old-proof"}
	a.pending.Store(phone, previous)
	a.client = mockClient(func(req *http.Request) string {
		if req.URL.Path == "/login/client/getLoginRandomCode" {
			var body map[string]any
			require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
			fields := object(object(body["content"])["fieldData"])
			require.Empty(t, fields["signSignatureString"])
			require.Empty(t, fields["key"])
			return `{"responseData":{"resultCode":"0000","data":{"smsId":"new"}}}`
		}
		require.Equal(t, "/login/client/userLoginNormal", req.URL.Path)
		return `{"responseData":{"resultCode":"1234","resultDesc":"rejected 123456"}}`
	})
	_, err = svc.RequestSMSCode(CarrierTelecom, phone)
	require.NoError(t, err)
	require.NotSame(t, previous, a.attempt(phone))
	_, err = svc.LoginWithSMS(CarrierTelecom, "", phone, "123456", "")
	require.ErrorContains(t, err, "[INVALID_CODE]")
	require.NotContains(t, err.Error(), "123456")
	require.True(t, a.attempt(phone).sent)
	accounts, err := svc.ListAccounts()
	require.NoError(t, err)
	require.Empty(t, accounts)
}
