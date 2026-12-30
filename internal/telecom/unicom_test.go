package telecom

import (
	"net/http"
	"testing"

	"graviton/internal/cred"

	"github.com/stretchr/testify/require"
)

func TestUnicomWebUsage(t *testing.T) {
	const phone = "13000000001"
	payload := &cred.TelecomCredentialPayload{Cookie: "session=mock"}
	client := mockClient(func(req *http.Request) string {
		require.Equal(t, "https", req.URL.Scheme)
		require.Equal(t, "mxx.client.10010.com", req.URL.Host)
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, payload.Cookie, req.Header.Get("Cookie"))
		require.Equal(t, "WT", req.PostFormValue("version"))
		switch req.URL.Path {
		case "/servicequerybusiness/operationservice/queryOcsPackageFlowLeftContentRevisedInJune":
			return `{
				"code":"0000", "mobile":"130****0001", "packageName":"测试套餐",
				"unshared":[{"type":"Data","details":[
					{"elemType":"3","flowType":"1","addUpItemName":"通用包","total":"2048","use":512},
					{"elemType":3,"flowType":1,"addUpItemName":"通用包","total":1024,"remain":0},
					{"elemType":"3","flowType":"2","addUpItemName":"定向包","total":10240,"remain":5120}
				]}],
				"shareData":{"details":[
					{"elemType":"3","flowType":"1","addUpItemName":"通用包","total":"2048","use":512},
					{"elemType":"3","flowType":"1","addUpItemName":"共享包","total":1024,"remain":1024,"endDate":"2030-06-01"}
				]},
				"resources":[
					{"type":"flow","userResource":6656,"remainResource":6656},
					{"type":"Voice","details":[{"elemType":"1","use":"12","remain":"88"}]},
					{"type":"smsList","details":[{"elemType":"2","use":"3","remain":"17"}]}
				]
			}`
		case "/servicequerybusiness/balancenew/accountBalancenew.htm":
			return `{"code":"0000","canusefeecustNew":"0","curntbalancecust":"30","realfeecustnew":"18.75","newDepositForTheMonth":20}`
		default:
			t.Fatalf("unexpected path %s", req.URL.Path)
			return ""
		}
	})
	snap, err := fetchUnicom(t.Context(), client, phone, payload, true, true)
	require.NoError(t, err)
	require.Equal(t, "测试套餐", snap.PackageName)
	require.Equal(t, new(4.0), snap.DataTotalGiB)
	require.Equal(t, new(2.5), snap.DataRemainingGiB)
	require.Equal(t, new(1.5), snap.DataUsedGiB)
	require.Equal(t, new(100.0), snap.VoiceTotal)
	require.Equal(t, new(0.0), snap.BalanceCNY)
	require.NotNil(t, snap.Bill)
	require.Equal(t, new(18.75), snap.Bill.MonthlySpend)
	require.Equal(t, new(20.0), snap.Bill.MonthlyPayment)
	require.NotNil(t, snap.Resources)
	require.Len(t, snap.Resources.Allowances, 6)
	require.Equal(t, "专属", snap.Resources.Allowances[2].Category)
	require.Equal(t, "2030-06-01", snap.Resources.Allowances[3].ValidUntil)
	require.Equal(t, "sms", snap.Resources.Allowances[5].Kind)
}

func TestUnicomSummaryWithUnavailableBill(t *testing.T) {
	client := mockClient(func(req *http.Request) string {
		if req.URL.Path == "/servicequerybusiness/balancenew/accountBalancenew.htm" {
			return `{"code":"0002"}`
		}
		return `{"resources":[{"type":"flow","userResource":1024,"remainResource":0}],"voiceSumresource":"50","voiceHeadUsed":"2"}`
	})
	snap, err := fetchUnicom(t.Context(), client, "13000000001", &cred.TelecomCredentialPayload{Cookie: "session=mock"}, true, false)
	require.NoError(t, err)
	require.Equal(t, new(1.0), snap.DataTotalGiB)
	require.Equal(t, new(0.0), snap.DataRemainingGiB)
	require.Equal(t, new(48.0), snap.VoiceRemaining)
	require.Nil(t, snap.Resources)
	require.Nil(t, snap.BalanceCNY)
	require.Equal(t, []string{"bill"}, snap.Unavailable)
}

func TestUnicomSessionErrors(t *testing.T) {
	for response, want := range map[string]error{
		`999998`:                      ErrAuthExpired,
		`{"code":"1001"}`:             ErrAuthExpired,
		`{"code":"0002"}`:             ErrCarrierRejected,
		`{"desmobile":"13000000002"}`: ErrPhoneMismatch,
	} {
		client := mockClient(func(*http.Request) string { return response })
		_, err := fetchUnicom(t.Context(), client, "13000000001", &cred.TelecomCredentialPayload{Cookie: "session=mock"}, true, true)
		require.ErrorIs(t, err, want, "response %s", response)
	}
}
