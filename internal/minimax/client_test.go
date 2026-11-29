package minimax

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	intervalEndMs = int64(1776373200000)
	weeklyEndMs   = int64(1776614400000)
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := NewClient(srv.Client())
	c.baseURL = srv.URL
	c.now = func() time.Time { return time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC) }
	return c
}

func writeJSON(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(body))
}

func TestFetchQuota_PrimaryModelTwoWindows(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/v1/token_plan/remains", r.URL.Path)
		assert.Equal(t, "Bearer sk-cp-key", r.Header.Get("Authorization"))
		writeJSON(w, `{"base_resp":{"status_code":0,"status_msg":"success"},"model_remains":[
			{"model_name":"speech-hd","current_interval_total_count":9000,"current_interval_usage_count":0},
			{"model_name":"MiniMax-M*","end_time":1776373200000,
			 "current_interval_total_count":1500,"current_interval_usage_count":228,"current_interval_status":1,
			 "current_weekly_total_count":700,"current_weekly_usage_count":100,"current_weekly_status":1,
			 "weekly_end_time":1776614400000,"weekly_boost_permille":1500}
		]}`)
	})

	snap, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.NoError(t, err)

	assert.Equal(t, "MiniMax-M*", snap.ModelName)
	assert.Equal(t, 1500, snap.Interval.TotalCount)
	assert.True(t, snap.Interval.HasCounts)
	// Without an explicit percent the legacy reading applies: usage_count is "remaining".
	assert.Equal(t, 228, snap.Interval.RemainingCount)
	assert.Equal(t, 1272, snap.Interval.UsedCount)
	assert.InDelta(t, 15.2, snap.Interval.RemainingPercent, 0.1)
	assert.Equal(t, time.UnixMilli(intervalEndMs).UTC().Format(time.RFC3339), snap.Interval.ResetAt)

	assert.Equal(t, 700, snap.Weekly.TotalCount)
	assert.Equal(t, 100, snap.Weekly.RemainingCount)
	assert.Equal(t, time.UnixMilli(weeklyEndMs).UTC().Format(time.RFC3339), snap.Weekly.ResetAt)
	assert.Equal(t, 1500, snap.WeeklyBoostPermille)
	assert.False(t, snap.NotInPlan)
	assert.False(t, snap.AuthInvalid)
	assert.Equal(t, "2026-11-28T00:00:00Z", snap.LastRefreshedAt)
}

func TestFetchQuota_FallsBackToGeneralModel(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":0},"model_remains":[
			{"model_name":"video","current_interval_total_count":10,"current_interval_usage_count":1},
			{"model_name":"general","current_interval_total_count":600,"current_interval_usage_count":60}
		]}`)
	})

	snap, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionChina)
	require.NoError(t, err)
	assert.Equal(t, "general", snap.ModelName)
	assert.Equal(t, 600, snap.Interval.TotalCount)
	assert.Equal(t, 60, snap.Interval.RemainingCount)
}

func TestFetchQuota_NoPrimaryModelListsActualNames(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":0},"model_remains":[
			{"model_name":"speech-hd"},{"model_name":"image-01"}
		]}`)
	})

	_, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNoPrimaryModel))
	assert.Contains(t, err.Error(), "speech-hd")
	assert.Contains(t, err.Error(), "image-01")
}

func TestFetchQuota_EmptyModelRemains(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":0},"model_remains":[]}`)
	})

	_, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNoPrimaryModel))
	assert.Contains(t, err.Error(), "model_remains 为空")
}

func TestFetchQuota_AuthInvalidByStatusCode(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":1004,"status_msg":"login fail: Please carry the API secret key"}}`)
	})

	_, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrAuthInvalid))
}

func TestFetchQuota_AuthInvalidByHTTPStatus(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"nope"}`))
	})

	_, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrAuthInvalid))
}

func TestFetchQuota_NotInPlanModel(t *testing.T) {
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":0},"model_remains":[
			{"model_name":"MiniMax-M*","current_interval_total_count":0,"current_interval_status":3,
			 "current_weekly_total_count":0,"current_weekly_status":3}
		]}`)
	})

	snap, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.NoError(t, err)
	assert.True(t, snap.NotInPlan)
	assert.False(t, snap.Interval.HasCounts)
	assert.False(t, snap.Weekly.HasCounts)
	assert.Empty(t, snap.Interval.ResetAt)
}

func TestFetchQuota_ResolvesUsageCountAgainstPercent(t *testing.T) {
	// usage_count=228 of 1500 with 85% remaining means the server is reporting "used".
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":0},"model_remains":[
			{"model_name":"MiniMax-M*","current_interval_total_count":1500,
			 "current_interval_usage_count":228,"current_interval_remaining_percent":85}
		]}`)
	})

	snap, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.NoError(t, err)
	assert.True(t, snap.Interval.HasCounts)
	assert.Equal(t, 228, snap.Interval.UsedCount)
	assert.Equal(t, 1272, snap.Interval.RemainingCount)
	assert.InDelta(t, 84.8, snap.Interval.RemainingPercent, 0.1)
}

func TestFetchQuota_UnresolvableCountsLeaveWindowWithoutData(t *testing.T) {
	// The reported percent (50) agrees with neither reading, so counts stay unresolved.
	client := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, `{"base_resp":{"status_code":0},"model_remains":[
			{"model_name":"MiniMax-M*","current_interval_total_count":1500,
			 "current_interval_usage_count":228,"current_interval_remaining_percent":50}
		]}`)
	})

	snap, err := client.FetchQuota(context.Background(), "sk-cp-key", RegionGlobal)
	require.NoError(t, err)
	assert.False(t, snap.Interval.HasCounts)
	assert.Equal(t, 1500, snap.Interval.TotalCount)
	assert.Equal(t, 0, snap.Interval.RemainingCount)
}

func TestBaseURLForRegion(t *testing.T) {
	globalURL, err := BaseURLForRegion("global")
	require.NoError(t, err)
	assert.Equal(t, DefaultBaseURLGlobal, globalURL)

	chinaURL, err := BaseURLForRegion(" CHINA ")
	require.NoError(t, err)
	assert.Equal(t, DefaultBaseURLChina, chinaURL)

	emptyURL, err := BaseURLForRegion("")
	require.NoError(t, err)
	assert.Equal(t, DefaultBaseURLGlobal, emptyURL)

	_, err = BaseURLForRegion("mars")
	assert.Error(t, err)
}

func TestIsMPlanAndPayAsYouGoKeys(t *testing.T) {
	assert.True(t, IsMPlanKey("sk-cp-abc"))
	assert.False(t, IsMPlanKey("sk-api-abc"))
	assert.True(t, IsPayAsYouGoKey("sk-api-abc"))
	assert.False(t, IsPayAsYouGoKey("sk-cp-abc"))
	assert.False(t, IsMPlanKey("sk-generic"))
}
