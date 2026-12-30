package telecom

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"graviton/internal/cred"

	"github.com/stretchr/testify/require"
)

func TestChinaTelecomLoginAndRefresh(t *testing.T) {
	const phone = "18912345678"
	var logins, queries int
	client := mockClient(func(r *http.Request) string {
		var body map[string]any
		if r.Method != http.MethodPost || r.URL.Scheme != "https" || json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("expected a JSON POST over HTTPS")
		}
		header := object(body["headerInfos"])
		fields := object(object(body["content"])["fieldData"])
		switch r.URL.Host {
		case "appgologin.189.cn:9031":
			logins++
			if r.URL.Path != "/login/client/userLoginNormal" || header["code"] != "userLoginNormal" ||
				fields["authentication"] != "345678" || anyToString(fields["loginAuthCipherAsymmertric"]) == "" {
				t.Fatal("invalid password exchange")
			}
			return `{"responseData":{"resultCode":"0000","data":{"loginSuccessResult":{"token":"session","provinceCode":"42","cityCode":"88","password":"123456"}}}}`
		case "appfuwu.189.cn:9021":
			queries++
			if r.URL.Path != "/query/qryImportantData" || header["token"] != "session" || fields["provinceCode"] != "42" ||
				fields["cityCode"] != "88" || fields["authentication"] != nil {
				t.Fatal("refresh should use only the saved session")
			}
			return `{"responseData":{"resultCode":"0000","data":{
				"flowInfo":{"totalAmount":{"balance":"9999999"},"commonFlow":{"used":"524288","balance":1048576},"specialAmount":{"balance":3145728}},
				"voiceInfo":{"voiceDataInfo":{"used":0,"total":"100"}},
				"smsInfo":{"dataInfo":{"usedAmount":"2","remainAmount":"8"}},
				"balanceInfo":{"indexBalanceDataInfo":{"balance":"0","arrear":"3.5"},"phoneBillRegion":{"subTitleHh":"28.50元"}}
			}}}`
		default:
			t.Fatal("unexpected host")
			return ""
		}
	})
	payload, err := loginChinaTelecom(t.Context(), client, phone, "123456")
	require.NoError(t, err)
	require.Equal(t, &cred.TelecomCredentialPayload{Carrier: CarrierTelecom, Token: "session", ProvinceCode: "42", CityCode: "88"}, payload)
	snap, err := fetchChinaTelecom(t.Context(), client, phone, payload, true, true)
	require.NoError(t, err)
	require.Equal(t, 1, logins)
	require.Equal(t, 1, queries)
	require.Equal(t, new(1.0), snap.DataRemainingGiB)
	require.Equal(t, new(1.5), snap.DataTotalGiB)
	require.Equal(t, new(100.0), snap.VoiceRemaining)
	require.Equal(t, new(-3.5), snap.BalanceCNY)
	require.NotNil(t, snap.Bill)
	require.Equal(t, new(28.5), snap.Bill.MonthlySpend)
	require.NotNil(t, snap.Resources)
	items := snap.Resources.Allowances
	require.Len(t, items, 4)
	require.Equal(t, new(3.0), items[1].Remaining)
	require.Equal(t, "sms", items[3].Kind)
	require.Equal(t, new(10.0), items[3].Total)
}

func TestChinaTelecomSessionImport(t *testing.T) {
	const phone = "18912345678"
	client := mockClient(func(*http.Request) string {
		t.Fatal("import should not perform password login")
		return ""
	})
	payload, err := loginChinaTelecom(t.Context(), client, phone, `{"token":"test","phonenum":"18912345678","provinceCode":42,"password":"not-saved"}`)
	require.NoError(t, err)
	require.Equal(t, &cred.TelecomCredentialPayload{Carrier: CarrierTelecom, Token: "test", ProvinceCode: "42"}, payload)
	_, err = loginChinaTelecom(t.Context(), client, phone, `{"token":"test","phonenum":"18912345670"}`)
	require.ErrorIs(t, err, ErrPhoneMismatch)
	for _, input := range []string{`{"password":"not-saved"}`, `{"token":`} {
		_, err := loginChinaTelecom(t.Context(), client, phone, input)
		require.ErrorIs(t, err, ErrInvalidSecret)
	}
}

func TestChinaTelecomPackageDetails(t *testing.T) {
	client := mockClient(func(*http.Request) string {
		return `{"responseData":{"resultCode":"0000","data":{"flowInfo":{
			"commonFlow":{"balance":1048576},
			"flowList":[{"title":"国内流量月包","leftTitle":"已用","rightTitle":"剩余","leftTitleHh":"512MB","rightTitleHh":"1GB"}]
		}}}}`
	})
	snap, err := fetchChinaTelecom(t.Context(), client, "18912345678", &cred.TelecomCredentialPayload{Token: "session"}, false, true)
	require.NoError(t, err)
	require.Equal(t, new(1.0), snap.DataRemainingGiB)
	require.Len(t, snap.Resources.Allowances, 1)
	require.Equal(t, "国内流量月包", snap.Resources.Allowances[0].Name)
	require.Equal(t, new(1.5), snap.Resources.Allowances[0].Total)
}

func TestChinaTelecomVerificationAndExpiry(t *testing.T) {
	const phone = "18912345678"
	requests := 0
	client := mockClient(func(r *http.Request) string {
		requests++
		if strings.HasPrefix(r.URL.Path, "/login/") {
			return `{"headerInfos":{"code":"0000"},"responseData":{"resultCode":"3006","resultDesc":"requires verification"}}`
		}
		return `{"headerInfos":{"code":"X201"}}`
	})
	_, err := loginChinaTelecom(t.Context(), client, phone, "123456")
	require.ErrorIs(t, err, ErrDeviceVerification)
	require.Equal(t, 1, requests)
	payload, err := loginChinaTelecom(t.Context(), client, phone, "session")
	require.NoError(t, err)
	require.Equal(t, "session", payload.Token)
	require.Equal(t, 1, requests)
	_, err = fetchChinaTelecom(t.Context(), client, phone, payload, false, false)
	require.ErrorIs(t, err, ErrAuthExpired)
	require.Equal(t, 2, requests)
}
