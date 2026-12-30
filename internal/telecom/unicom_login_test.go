package telecom

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnicomSMSLogin(t *testing.T) {
	const phone, code = "13000000001", "123456"
	var device string
	var calls int
	client := newCarrierClient()
	client.Jar, _ = cookiejar.New(nil)
	client.Transport = testRoundTrip(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "https://m.client.10010.com", req.URL.Scheme+"://"+req.URL.Host)
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, "android@13.0300", req.PostFormValue("version"))
		require.NotEmpty(t, req.PostFormValue("mobile"))
		require.NotEqual(t, phone, req.PostFormValue("mobile"))
		var body, cookie string
		switch calls {
		case 1:
			require.Equal(t, "/mobileService/sendRadomNum.htm", req.URL.Path)
			require.Equal(t, "6", req.PostFormValue("loginCodeLen"))
			device = req.PostFormValue("deviceId")
			require.NotEmpty(t, device)
			body, cookie = `{"rsp_code":"0000"}`, "pending=test; Path=/; Secure"
		case 2:
			require.Equal(t, "/mobileService/radomLogin.htm", req.URL.Path)
			require.Equal(t, device, req.PostFormValue("deviceId"))
			require.Contains(t, req.Header.Get("Cookie"), "pending=test")
			require.NotEmpty(t, req.PostFormValue("password"))
			require.NotEqual(t, code, req.PostFormValue("password"))
			body = `{"code":"0","ecs_acc":"account","token_online":"ignored","desmobile":"130****0001"}`
			cookie = "ecs_token=test-token; Path=/; Secure; HttpOnly"
		default:
			t.Fatal("unexpected additional login request")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Set-Cookie": {cookie}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	require.NoError(t, requestUnicomSMS(t.Context(), client, phone))
	payload, err := loginUnicomSMS(t.Context(), client, phone, code)
	require.NoError(t, err)
	require.Equal(t, "app", payload.Channel)
	require.Equal(t, CarrierUnicom, payload.Carrier)
	require.Equal(t, "ecs_token=test-token; ecs_acc=account", payload.Cookie)
	require.Equal(t, 2, calls)

	query := mockClient(func(req *http.Request) string {
		require.Equal(t, "m.client.10010.com", req.URL.Host)
		require.Equal(t, payload.Cookie, req.Header.Get("Cookie"))
		require.NotEqual(t, "WT", req.PostFormValue("version"))
		return `{"code":"0","voiceSumresource":90,"voiceHeadUsed":7}`
	})
	snap, err := fetchUnicom(t.Context(), query, phone, payload, false, false)
	require.NoError(t, err)
	require.Equal(t, new(83.0), snap.VoiceRemaining)
}

func TestUnicomSMSStopsOnChallenge(t *testing.T) {
	const phone = "13000000001"
	for reply, want := range map[string]error{
		`{"code":"ECS99998","url":"https://img.client.10010.com/loginRisk/index.html"}`: ErrDeviceVerification,
		`{"code":"ECS99999","type":"4"}`:                                                ErrDeviceVerification,
		`{"code":"2"}`:                                                                  ErrInvalidCode,
		`{"code":"0","token_online":"renewal-only"}`:                                    ErrProtocolError,
		`{"code":"0","desmobile":"13000000002","ecs_token":"mock"}`:                     ErrPhoneMismatch,
	} {
		calls := 0
		client := mockClient(func(*http.Request) string {
			calls++
			return reply
		})
		client.Jar, _ = cookiejar.New(nil)
		if want == ErrDeviceVerification {
			require.ErrorIs(t, requestUnicomSMS(t.Context(), client, phone), want)
			require.Equal(t, 1, calls)
			calls = 0
		}
		payload, err := loginUnicomSMS(t.Context(), client, phone, "123456")
		require.ErrorIs(t, err, want)
		require.Nil(t, payload)
		require.Equal(t, 1, calls)
	}
}
