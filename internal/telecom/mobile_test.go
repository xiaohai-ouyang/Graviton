package telecom

import (
	"net/http"
	"testing"

	"graviton/internal/cred"

	"github.com/stretchr/testify/require"
)

func TestMobileWebUsage(t *testing.T) {
	const phone = "13800001234"
	payload := &cred.TelecomCredentialPayload{Cookie: "jsessionid-cmcc=test"}
	client := mockClient(func(req *http.Request) string {
		require.Equal(t, "https", req.URL.Scheme)
		require.Equal(t, "shop.10086.cn", req.URL.Host)
		require.Equal(t, http.MethodGet, req.Method)
		require.Equal(t, payload.Cookie, req.Header.Get("Cookie"))
		require.Equal(t, "XMLHttpRequest", req.Header.Get("X-Requested-With"))
		switch req.URL.Path {
		case "/i/v1/auth/loginfo":
			return `{"retCode":"000000","data":{"loginValue":"138****1234"}}`
		case "/i/v1/fee/planbal/" + phone:
			return `{"retCode":"000000","data":{"planRemain":[{"type":"1","arr":[
				{"mealName":"基础包","resInfos":[
					{"resCode":"04","unit":"05","resConInfo":{"totalMeal":"5"},"secResInfos":[
						{"resConName":"国内通用流量","resConInfo":{"totalMeal":"2","balMeal":"0.5"}},
						{"resConName":"10-视频流量","resConInfo":{"totalMeal":"3","useMeal":"1"}}
					]},
					{"resCode":"01","resConName":"语音","resConInfo":{"useMeal":10,"balMeal":"0"}},
					{"resCode":"02","resConName":"短信","resConInfo":{"balMeal":"60"}}
				]},
				{"mealName":"结转流量","resInfos":[
					{"resCode":"04","resConInfo":{"unit":"04","totalMeal":1024,"useMeal":"512"}}
				]}
			]},{"type":"2","arr":[{"resInfos":[{"resCode":"04","useMeal":8192}]}]}]}}`
		case "/i/v1/busi/plan/" + phone:
			return `{"retCode":"000000","data":{"curPlanName":"移动测试套餐"}}`
		case "/i/v1/fee/real/" + phone:
			// Fixture generated independently from {"realBalanceFee":"0.00","realFee":"16.25"}.
			return `{"retCode":"000000","data":{"outParam":"MXRjU0VVTFdTU3N3ZXA3Qm8zWFpRZDV6VHhZd0gwT0NRN0hYTFpQV2ZwWVVNNXhxMjdwbEhVOXpIbTNNQzY1cQ=="}}`
		default:
			t.Fatalf("unexpected query path %s", req.URL.Path)
			return ""
		}
	})
	snap, err := fetchMobile(t.Context(), client, phone, payload, true, true)
	require.NoError(t, err)
	require.Equal(t, "移动测试套餐", snap.PackageName)
	require.Equal(t, new(3.0), snap.DataTotalGiB)
	require.Equal(t, new(2.0), snap.DataUsedGiB)
	require.Equal(t, new(1.0), snap.DataRemainingGiB)
	require.Equal(t, new(0.0), snap.VoiceRemaining)
	require.Equal(t, new(10.0), snap.VoiceTotal)
	require.Equal(t, new(0.0), snap.BalanceCNY)
	require.NotNil(t, snap.Bill)
	require.Equal(t, new(16.25), snap.Bill.MonthlySpend)
	require.NotNil(t, snap.Resources)
	require.Equal(t, new(0.5), snap.Resources.RolloverRemainingGiB)
	require.Len(t, snap.Resources.Allowances, 5)
	require.Equal(t, "定向", snap.Resources.Allowances[1].Category)
	require.Equal(t, "sms", snap.Resources.Allowances[3].Kind)
}

func TestMobileWebSessionErrors(t *testing.T) {
	for response, want := range map[string]error{
		`{"retCode":"500003"}`: ErrAuthExpired,
		`{"retCode":"000000","data":{"loginValue":"138****5678"}}`: ErrPhoneMismatch,
		`{"retCode":"000000","data":{"outParam":"YWJjZA=="}}`:      ErrProtocolError,
	} {
		client := mockClient(func(req *http.Request) string {
			require.Equal(t, "/i/v1/auth/loginfo", req.URL.Path)
			return response
		})
		_, err := fetchMobile(t.Context(), client, "13800001234", &cred.TelecomCredentialPayload{Cookie: "session=test"}, true, true)
		require.ErrorIs(t, err, want)
	}
}
