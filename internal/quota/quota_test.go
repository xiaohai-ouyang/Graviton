package quota

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"graviton/internal/storage"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQuota_FetchCompleteQuota_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer valid-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/loadCodeAssist":
			_ = json.NewEncoder(w).Encode(LoadProjectResponse{
				ProjectID: "proj-123",
				PaidTier: &Tier{
					ID:   "g1-pro-tier",
					Name: "Pro Tier",
				},
			})
		case "/retrieveUserQuotaSummary":
			frac5h := 0.65
			fracWeek := 0.85
			_ = json.NewEncoder(w).Encode(RawQuotaSummaryResponse{
				Groups: []RawQuotaSummaryGroup{
					{
						DisplayName: "Gemini",
						Buckets: []RawQuotaSummaryBucket{
							{BucketID: "gemini_5h", Window: "5h", RemainingFraction: &frac5h, ResetTime: "2026-11-04T05:00:00Z"},
							{BucketID: "gemini_weekly", Window: "7d", RemainingFraction: &fracWeek, ResetTime: "2026-11-08T00:00:00Z"},
						},
					},
				},
			})
		case "/fetchAvailableModels":
			fracModel := 0.90
			_ = json.NewEncoder(w).Encode(RawQuotaResponse{
				Models: map[string]RawModelInfo{
					"gemini-2.5-flash": {
						DisplayName: "Gemini 2.5 Flash",
						QuotaInfo: &RawQuotaInfo{
							RemainingFraction: &fracModel,
							ResetTime:         "2026-11-04T06:00:00Z",
						},
					},
					"gemini-disabled": {
						DisplayName: "Disabled Model",
						Disabled:    new(bool), // true
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewQuotaService(server.Client())
	svc.LoadProjectEndpoints = []string{server.URL + "/loadCodeAssist"}
	svc.QuotaSummaryEndpoints = []string{server.URL + "/retrieveUserQuotaSummary"}
	svc.AvailableModelEndpoints = []string{server.URL + "/fetchAvailableModels"}

	snap, err := svc.FetchCompleteQuota(context.Background(), "valid-token", nil)
	require.NoError(t, err)

	assert.Equal(t, "PRO", snap.SubscriptionTier)
	// Remaining percentage should pick the 5h bucket 65%
	assert.Equal(t, 65, snap.RemainingPercentage)
	assert.Equal(t, "2026-11-04T05:00:00Z", snap.ResetTime)
	assert.False(t, snap.IsForbidden)
	require.Len(t, snap.Groups, 1)
	assert.Equal(t, "Gemini", snap.Groups[0].DisplayName)
	require.Len(t, snap.Groups[0].Buckets, 2)
}

func TestProGeminiConsumerWindows(t *testing.T) {
	var loads, fallback, detections atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A browser/Electron UA receives HTTP 200 but only the third-party windows.
		assert.Equal(t, "antigravity/hub/2.43.1 (aidev_client; os_type=windows; arch=amd64; cl=1051944599)", r.UserAgent())
		assert.Equal(t, "consumer", r.Header.Get("X-Aicode-Account-Track"))
		if r.URL.Path == "/load" {
			project := "aicode-consumers"
			if loads.Add(1) > 1 {
				project = "" // use the cached project on subsequent refreshes
			}
			_ = json.NewEncoder(w).Encode(LoadProjectResponse{ProjectID: project, PaidTier: &Tier{ID: "g1-pro-tier"}})
			return
		}
		var payload map[string]string
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		assert.Equal(t, "aicode-consumers", payload["project"])
		switch r.URL.Path {
		case "/models":
			w.Write([]byte(`{"models":{"gemini-3-flash":{"quotaInfo":{"remainingFraction":0.57}}}}`))
		case "/summary":
			w.Write([]byte(`{"groups":[{"displayName":"Claude and GPT models","buckets":[{"bucketId":"3p-5h","window":"5h","remainingFraction":1}]}]}`))
		case "/fallback":
			if fallback.Add(1) > 1 {
				w.WriteHeader(503)
				return
			}
			w.Write([]byte(`{"groups":[{"buckets":[{"bucketId":"gemini-weekly","window":"weekly","remainingFraction":0.637,"resetTime":"2030-01-04T04:12:15Z"},{"bucketId":"gemini-5h","window":"5h","remainingFraction":0.893,"resetTime":"2030-01-01T06:22:17Z"}]},{"displayName":"Claude and GPT models","buckets":[{"bucketId":"3p-5h","window":"5h","remainingFraction":1}]}]}`))
		}
	}))
	defer server.Close()
	svc := NewQuotaService(server.Client())
	svc.HubBuild = func() (string, string) {
		detections.Add(1)
		return "2.43.1", "1051944599"
	}
	svc.LoadProjectEndpoints = []string{server.URL + "/load"}
	svc.AvailableModelEndpoints = []string{server.URL + "/models"}
	svc.QuotaSummaryEndpoints = []string{server.URL + "/summary", server.URL + "/fallback"}
	snap, err := svc.FetchAccountQuota(context.Background(), "test", nil, "", true)
	require.NoError(t, err)
	require.Len(t, snap.Groups, 2)
	require.Len(t, snap.Groups[0].Buckets, 2)
	assert.Equal(t, "Gemini Models", snap.Groups[0].DisplayName)
	assert.Equal(t, 0.637, snap.Groups[0].Buckets[0].RemainingFraction)
	assert.Equal(t, 0.893, snap.Groups[0].Buckets[1].RemainingFraction)
	assert.Equal(t, "2030-01-01T06:22:17Z", snap.Groups[0].Buckets[1].ResetTime)
	snap.LastRefreshedAt = "previous"
	retained, err := svc.FetchCompleteQuota(context.Background(), "test", &snap)
	require.Error(t, err)
	assert.Equal(t, snap.Groups, retained.Groups)
	assert.Equal(t, "previous", retained.LastRefreshedAt)
	assert.NotEmpty(t, retained.ErrorMessage)
	assert.EqualValues(t, 2, detections.Load(), "detect once per refresh, including fallback requests")
}

func TestQuotaHubFallbackUsesCompletePair(t *testing.T) {
	svc := NewQuotaService(nil)
	svc.HubBuild = func() (string, string) { return "2.99.0", "" }
	assert.Equal(t, "antigravity/hub/2.42.0 (aidev_client; os_type=windows; arch=amd64; cl=1047352452)", svc.request().userAgent)
}

func TestQuotaSummaryTrackRetry(t *testing.T) {
	for _, reason := range []string{"SUBSCRIPTION_REQUIRED", "PERMISSION_DENIED"} {
		t.Run(reason, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					assert.Empty(t, r.Header.Get("X-Aicode-Account-Track"))
					w.WriteHeader(403)
					w.Write([]byte(`{"error":{"details":[{"reason":"` + reason + `"}]}}`))
					return
				}
				assert.Equal(t, "consumer", r.Header.Get("X-Aicode-Account-Track"))
				w.Write([]byte(`{"groups":[]}`))
			}))
			defer server.Close()
			svc := NewQuotaService(server.Client())
			svc.QuotaSummaryEndpoints = []string{server.URL}
			_, err := svc.FetchQuotaSummary(context.Background(), "test", "project")
			if reason == "SUBSCRIPTION_REQUIRED" {
				require.NoError(t, err)
				assert.EqualValues(t, 2, calls.Load())
			} else {
				require.ErrorIs(t, err, ErrForbidden)
				assert.EqualValues(t, 1, calls.Load())
			}
		})
	}
}

func TestProGeminiModelFallback(t *testing.T) {
	for _, tc := range []struct {
		name, quota string
		want        int
	}{
		{"remaining", `"remainingFraction":0.37,`, 37},
		{"omitted zero", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/project":
					_ = json.NewEncoder(w).Encode(LoadProjectResponse{ProjectID: "test", PaidTier: &Tier{ID: "g1-pro-tier"}})
				case "/summary":
					w.Write([]byte(`{"groups":[{"displayName":"Claude and GPT models","buckets":[{"bucketId":"3p-weekly","window":"weekly","remainingFraction":1}]}]}`))
				case "/models":
					w.Write([]byte(`{"models":{
						"gemini-3-flash":{"quotaInfo":{` + tc.quota + `"resetTime":"2026-12-18T13:54:04Z"}},
						"gemini-3.8-flash-tiered":{"quotaInfo":{"remainingFraction":0.8}},
						"gemini-3.1-flash-image":{"quotaInfo":{"remainingFraction":0}},
						"gemini-disabled":{"quotaInfo":{"remainingFraction":0}}
					}}`))
				}
			}))
			defer server.Close()
			svc := NewQuotaService(server.Client())
			svc.LoadProjectEndpoints = []string{server.URL + "/project"}
			svc.QuotaSummaryEndpoints = []string{server.URL + "/summary"}
			svc.AvailableModelEndpoints = []string{server.URL + "/models"}
			snap, err := svc.FetchCompleteQuota(context.Background(), "test", nil)
			require.NoError(t, err)
			require.Len(t, snap.Groups, 2)
			require.Equal(t, "Gemini Models", snap.Groups[0].DisplayName)
			require.Len(t, snap.Groups[0].Buckets, 1)
			b := snap.Groups[0].Buckets[0]
			assert.Equal(t, "model", b.Window)
			assert.Equal(t, float64(tc.want)/100, b.RemainingFraction)
			assert.Equal(t, "2026-12-18T13:54:04Z", b.ResetTime)
			assert.Equal(t, "Claude and GPT models", snap.Groups[1].DisplayName)
			assert.Equal(t, tc.want, snap.RemainingPercentage)
		})
	}
}

func TestExhaustedSummaryWindowPreserved(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"groups":[{"displayName":"Gemini Models","buckets":[{},{"bucketId":"gemini-weekly","window":"weekly"}]}]}`))
	}))
	defer server.Close()
	svc := NewQuotaService(server.Client())
	svc.QuotaSummaryEndpoints = []string{server.URL}
	groups, err := svc.FetchQuotaSummary(context.Background(), "test", "")
	require.NoError(t, err)
	groups = fillGeminiGroup(groups, storage.QuotaBucket{RemainingFraction: 1})
	require.Len(t, groups, 1)
	require.Len(t, groups[0].Buckets, 1)
	assert.Equal(t, 0.0, groups[0].Buckets[0].RemainingFraction)
}

func TestQuota_EndpointFallback(t *testing.T) {
	primaryAttempts := 0
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryAttempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()

	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(LoadProjectResponse{
			ProjectID: "proj-fallback",
			CurrentTier: &Tier{
				ID: "free-tier",
			},
		})
	}))
	defer secondary.Close()

	svc := NewQuotaService(secondary.Client())
	svc.LoadProjectEndpoints = []string{primary.URL, secondary.URL}

	projID, tier, err := svc.FetchProjectAndTier(context.Background(), "test-token")
	require.NoError(t, err)
	assert.Equal(t, "proj-fallback", projID)
	assert.Equal(t, "FREE", tier)
	assert.Equal(t, 1, primaryAttempts)
}

func TestQuota_401Unauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	svc := NewQuotaService(server.Client())
	svc.LoadProjectEndpoints = []string{server.URL}

	_, err := svc.FetchCompleteQuota(context.Background(), "expired-token", nil)
	assert.ErrorIs(t, err, ErrUnauthorized)
}

func TestQuota_403Forbidden(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`Account is restricted`))
	}))
	defer server.Close()

	svc := NewQuotaService(server.Client())
	svc.LoadProjectEndpoints = []string{server.URL}

	last := &storage.QuotaSnapshot{
		SubscriptionTier: "PRO",
		Groups: []storage.QuotaGroup{
			{DisplayName: "OldGroup"},
		},
	}
	snap, err := svc.FetchCompleteQuota(context.Background(), "forbidden-token", last)
	assert.ErrorIs(t, err, ErrForbidden)
	assert.True(t, snap.IsForbidden)
	assert.Contains(t, snap.ErrorMessage, "403")
	assert.Len(t, snap.Groups, 1) // preserved
}

func TestQuota_StickyPreferredEndpoint(t *testing.T) {
	var primaryHits atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer primary.Close()

	secondary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/loadCodeAssist":
			_ = json.NewEncoder(w).Encode(LoadProjectResponse{
				ProjectID:   "proj-sticky",
				CurrentTier: &Tier{ID: "pro-tier"},
			})
		case "/retrieveUserQuotaSummary":
			f := 0.8
			_ = json.NewEncoder(w).Encode(RawQuotaSummaryResponse{
				Groups: []RawQuotaSummaryGroup{
					{
						DisplayName: "Gemini",
						Buckets:     []RawQuotaSummaryBucket{{BucketID: "g_5h", Window: "5h", RemainingFraction: &f}},
					},
				},
			})
		case "/fetchAvailableModels":
			_ = json.NewEncoder(w).Encode(RawQuotaResponse{Models: map[string]RawModelInfo{}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer secondary.Close()

	svc := NewQuotaService(secondary.Client())
	svc.LoadProjectEndpoints = []string{primary.URL + "/loadCodeAssist", secondary.URL + "/loadCodeAssist"}
	svc.QuotaSummaryEndpoints = []string{primary.URL + "/retrieveUserQuotaSummary", secondary.URL + "/retrieveUserQuotaSummary"}
	svc.AvailableModelEndpoints = []string{primary.URL + "/fetchAvailableModels", secondary.URL + "/fetchAvailableModels"}

	// First call hits primary once on loadCodeAssist, falls back to secondary, and reuses secondary host for summary & models.
	snap1, err := svc.FetchCompleteQuota(context.Background(), "tok", nil)
	require.NoError(t, err)
	assert.Equal(t, 80, snap1.RemainingPercentage)
	assert.Equal(t, int32(1), primaryHits.Load())

	// Second call should go straight to secondary for all 3 APIs without hitting primary again.
	snap2, err := svc.FetchCompleteQuota(context.Background(), "tok", nil)
	require.NoError(t, err)
	assert.Equal(t, 80, snap2.RemainingPercentage)
	assert.Equal(t, int32(1), primaryHits.Load())
}

func TestQuota_ParallelSummaryAndModels(t *testing.T) {
	bothArrived := make(chan struct{})
	var waiting atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/loadCodeAssist":
			_ = json.NewEncoder(w).Encode(LoadProjectResponse{
				ProjectID:   "proj-par",
				CurrentTier: &Tier{ID: "free-tier"},
			})
		case "/retrieveUserQuotaSummary", "/fetchAvailableModels":
			if waiting.Add(1) == 2 {
				close(bothArrived)
			}
			select {
			case <-bothArrived:
			case <-time.After(2 * time.Second):
				w.WriteHeader(http.StatusGatewayTimeout)
				return
			}
			if r.URL.Path == "/retrieveUserQuotaSummary" {
				f := 0.5
				_ = json.NewEncoder(w).Encode(RawQuotaSummaryResponse{
					Groups: []RawQuotaSummaryGroup{
						{
							DisplayName: "Claude",
							Buckets:     []RawQuotaSummaryBucket{{BucketID: "c_5h", Window: "5h", RemainingFraction: &f}},
						},
					},
				})
			} else {
				_ = json.NewEncoder(w).Encode(RawQuotaResponse{Models: map[string]RawModelInfo{}})
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	svc := NewQuotaService(server.Client())
	svc.LoadProjectEndpoints = []string{server.URL + "/loadCodeAssist"}
	svc.QuotaSummaryEndpoints = []string{server.URL + "/retrieveUserQuotaSummary"}
	svc.AvailableModelEndpoints = []string{server.URL + "/fetchAvailableModels"}

	snap, err := svc.FetchCompleteQuota(context.Background(), "tok", nil)
	require.NoError(t, err)
	assert.Equal(t, 50, snap.RemainingPercentage)
}

func TestQuota_AttemptTimeoutFallsBack(t *testing.T) {
	unblockSlow := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-unblockSlow:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(unblockSlow)
		slow.Close()
	}()

	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(LoadProjectResponse{
			ProjectID:   "proj-fast",
			CurrentTier: &Tier{ID: "pro-tier"},
		})
	}))
	defer fast.Close()

	svc := NewQuotaService(fast.Client())
	svc.AttemptTimeout = 120 * time.Millisecond
	svc.LoadProjectEndpoints = []string{slow.URL, fast.URL}

	start := time.Now()
	projID, tier, err := svc.FetchProjectAndTier(context.Background(), "tok")
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.Equal(t, "proj-fast", projID)
	assert.Equal(t, "PRO", tier)
	assert.Less(t, elapsed, time.Second)
}

func TestNormalizeSubscriptionTier_UltraVariants(t *testing.T) {
	assert.Equal(t, "ULTRA 20X", NormalizeSubscriptionTier("g1-ultra-20x-tier"))
	assert.Equal(t, "ULTRA 20X", NormalizeSubscriptionTier("g1-ultra-tier Google AI Ultra 20x"))
	assert.Equal(t, "ULTRA 5X", NormalizeSubscriptionTier("g1-ultra-5x-tier"))
	assert.Equal(t, "ULTRA 5X", NormalizeSubscriptionTier("g1-ultra-tier Google AI Ultra 5x"))
	assert.Equal(t, "ULTRA", NormalizeSubscriptionTier("g1-ultra-tier"))
	assert.Equal(t, "PRO", NormalizeSubscriptionTier("g1-pro-tier Pro Tier"))
	assert.Equal(t, "FREE", NormalizeSubscriptionTier("free-tier"))
	assert.Equal(t, "FREE", NormalizeSubscriptionTier(""))
}
