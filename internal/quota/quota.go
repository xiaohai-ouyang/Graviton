package quota

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"graviton/internal/storage"
)

var (
	LoadProjectEndpoints = []string{
		"https://daily-cloudcode-pa.googleapis.com/v1internal:loadCodeAssist",
		"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:loadCodeAssist",
		"https://cloudcode-pa.googleapis.com/v1internal:loadCodeAssist",
	}

	// Match the upstream quota hosts. The loadCodeAssist production fallback
	// can report different Gemini balances and must not supply quota data.
	AvailableModelsEndpoints = []string{
		"https://daily-cloudcode-pa.googleapis.com/v1internal:fetchAvailableModels",
		"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:fetchAvailableModels",
	}

	QuotaSummaryEndpoints = []string{
		"https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary",
		"https://daily-cloudcode-pa.sandbox.googleapis.com/v1internal:retrieveUserQuotaSummary",
	}
)

// Fall back to the verified pair from Antigravity-Manager v5.0.8.
// Never combine a local version with a build number from another release.
const hubAgentFormat = "antigravity/hub/%s (aidev_client; os_type=windows; arch=amd64; cl=%s)"

const consumerProject = "aicode-consumers"

var (
	ErrUnauthorized      = errors.New("401 unauthorized")
	ErrForbidden         = errors.New("403 forbidden")
	errSubscriptionTrack = fmt.Errorf("%w: SUBSCRIPTION_REQUIRED", ErrForbidden)
)

// Tier represents subscription tier in loadCodeAssist response.
type Tier struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	IsDefault bool   `json:"isDefault,omitempty"`
}

// LoadProjectResponse represents the response from loadCodeAssist.
type LoadProjectResponse struct {
	ProjectID    string `json:"cloudaicompanionProject,omitempty"`
	CurrentTier  *Tier  `json:"currentTier,omitempty"`
	PaidTier     *Tier  `json:"paidTier,omitempty"`
	AllowedTiers []Tier `json:"allowedTiers,omitempty"`
}

// RawQuotaInfo represents remainingFraction inside a model's quotaInfo.
type RawQuotaInfo struct {
	RemainingFraction *float64 `json:"remainingFraction,omitempty"`
	ResetTime         string   `json:"resetTime,omitempty"`
}

// RawModelInfo represents a single model in fetchAvailableModels.
type RawModelInfo struct {
	DisplayName string        `json:"displayName,omitempty"`
	QuotaInfo   *RawQuotaInfo `json:"quotaInfo,omitempty"`
	Disabled    *bool         `json:"disabled,omitempty"`
	Model       string        `json:"model,omitempty"`
}

// RawQuotaResponse represents the response from fetchAvailableModels.
type RawQuotaResponse struct {
	Models                  map[string]RawModelInfo                          `json:"models"`
	DeprecatedModelIDs      map[string]map[string]string                     `json:"deprecatedModelIds,omitempty"`
	AgentModelSorts         []struct{ Groups []struct{ ModelIDs []string } } `json:"agentModelSorts,omitempty"`
	ImageGenerationModelIDs []string                                         `json:"imageGenerationModelIds,omitempty"`
	TieredModelIDs          map[string][]string                              `json:"tieredModelIds,omitempty"`
}

// RawQuotaSummaryBucket represents a bucket in retrieveUserQuotaSummary.
type RawQuotaSummaryBucket struct {
	BucketID          string   `json:"bucketId,omitempty"`
	Window            string   `json:"window,omitempty"`
	RemainingFraction *float64 `json:"remainingFraction,omitempty"`
	ResetTime         string   `json:"resetTime,omitempty"`
	DisplayName       string   `json:"displayName,omitempty"`
	Description       string   `json:"description,omitempty"`
}

// RawQuotaSummaryGroup represents a group in retrieveUserQuotaSummary.
type RawQuotaSummaryGroup struct {
	DisplayName string                  `json:"displayName,omitempty"`
	Description string                  `json:"description,omitempty"`
	Buckets     []RawQuotaSummaryBucket `json:"buckets,omitempty"`
}

// RawQuotaSummaryResponse represents the response from retrieveUserQuotaSummary.
type RawQuotaSummaryResponse struct {
	Groups []RawQuotaSummaryGroup `json:"groups"`
}

const defaultAttemptTimeout = 8 * time.Second

// QuotaService queries and merges quota info across endpoints.
type QuotaService struct {
	HubBuild                func() (version, cl string)
	HTTPClient              *http.Client
	LoadProjectEndpoints    []string
	AvailableModelEndpoints []string
	QuotaSummaryEndpoints   []string
	AttemptTimeout          time.Duration

	endpointMu         sync.RWMutex
	preferredEndpoints map[string]string
	preferredHost      string
}

// NewQuotaService creates a QuotaService with default fallback endpoints.
func NewQuotaService(client *http.Client) *QuotaService {
	if client == nil {
		client = &http.Client{
			Timeout: 15 * time.Second,
		}
	}
	return &QuotaService{
		HTTPClient:              client,
		LoadProjectEndpoints:    LoadProjectEndpoints,
		AvailableModelEndpoints: AvailableModelsEndpoints,
		QuotaSummaryEndpoints:   QuotaSummaryEndpoints,
		AttemptTimeout:          defaultAttemptTimeout,
		preferredEndpoints:      make(map[string]string),
	}
}

func extractHostPrefix(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (s *QuotaService) orderedEndpoints(apiKind string, endpoints []string, hintHost string) []string {
	if len(endpoints) <= 1 {
		return endpoints
	}

	s.endpointMu.RLock()
	cachedEP := ""
	if s.preferredEndpoints != nil {
		cachedEP = s.preferredEndpoints[apiKind]
	}
	globalHost := s.preferredHost
	s.endpointMu.RUnlock()

	ordered := make([]string, 0, len(endpoints))
	seen := make(map[string]struct{}, len(endpoints))
	appendUnique := func(ep string) {
		if _, ok := seen[ep]; ok {
			return
		}
		seen[ep] = struct{}{}
		ordered = append(ordered, ep)
	}

	if cachedEP != "" {
		for _, ep := range endpoints {
			if ep == cachedEP {
				appendUnique(ep)
				break
			}
		}
	}
	if hintHost != "" {
		for _, ep := range endpoints {
			if extractHostPrefix(ep) == hintHost {
				appendUnique(ep)
			}
		}
	}
	if globalHost != "" && globalHost != hintHost {
		for _, ep := range endpoints {
			if extractHostPrefix(ep) == globalHost {
				appendUnique(ep)
			}
		}
	}
	for _, ep := range endpoints {
		appendUnique(ep)
	}
	return ordered
}

func (s *QuotaService) recordSuccessfulEndpoint(apiKind, endpoint string) {
	host := extractHostPrefix(endpoint)
	s.endpointMu.Lock()
	if s.preferredEndpoints == nil {
		s.preferredEndpoints = make(map[string]string)
	}
	s.preferredEndpoints[apiKind] = endpoint
	if host != "" {
		s.preferredHost = host
	}
	s.endpointMu.Unlock()
}

func (s *QuotaService) attemptContext(ctx context.Context, hasFallbacks bool) (context.Context, context.CancelFunc) {
	if !hasFallbacks {
		return ctx, func() {}
	}
	timeout := s.AttemptTimeout
	if timeout <= 0 {
		timeout = defaultAttemptTimeout
	}
	return context.WithTimeout(ctx, timeout)
}

// Pin the same build across the project, model and summary calls, including retries.
type quotaRequest struct {
	*QuotaService
	userAgent string
}

func (s *QuotaService) request() quotaRequest {
	var version, cl string
	if s.HubBuild != nil {
		version, cl = s.HubBuild()
	}
	if version == "" || cl == "" {
		version, cl = "2.42.0", "1047352452"
	}
	return quotaRequest{s, fmt.Sprintf(hubAgentFormat, version, cl)}
}

// doJSONPost sends a POST request with JSON body to a single endpoint and decodes the JSON response.
// Response body is always drained/closed before returning so keep-alive connections can be reused.
func (s quotaRequest) doJSONPost(ctx context.Context, endpoint, accessToken string, reqBody []byte, consumer bool, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", s.userAgent)
	if consumer {
		req.Header.Set("X-Aicode-Account-Track", "consumer")
	}

	resp, err := s.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode == http.StatusForbidden {
		var body struct {
			Error struct {
				Status, Reason, Message string
				Details                 []struct{ Reason string }
			}
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&body) == nil {
			const mismatch = "SUBSCRIPTION_REQUIRED"
			e := body.Error
			if e.Status == mismatch || e.Reason == mismatch || strings.Contains(e.Message, mismatch) {
				return errSubscriptionTrack
			}
			for _, d := range e.Details {
				if d.Reason == mismatch {
					return errSubscriptionTrack
				}
			}
		}
		return ErrForbidden
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return err
	}
	return nil
}

// NormalizeSubscriptionTier normalizes tier string to FREE, PRO, ULTRA, ULTRA 5X, ULTRA 20X, etc.
func NormalizeSubscriptionTier(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "ultra"):
		switch {
		case strings.Contains(lower, "20x") || strings.Contains(lower, "20_x") || strings.Contains(lower, "20-x"):
			return "ULTRA 20X"
		case strings.Contains(lower, "5x") || strings.Contains(lower, "5_x") || strings.Contains(lower, "5-x"):
			return "ULTRA 5X"
		default:
			return "ULTRA"
		}
	case strings.Contains(lower, "pro"):
		return "PRO"
	case strings.Contains(lower, "enterprise"):
		return "ENTERPRISE"
	case strings.Contains(lower, "team"):
		return "TEAM"
	default:
		return "FREE"
	}
}

func combineTierFields(t *Tier) string {
	if t == nil {
		return ""
	}
	return strings.TrimSpace(t.ID + " " + t.Name)
}

// FetchProjectAndTier calls loadCodeAssist across fallback endpoints.
func (s *QuotaService) FetchProjectAndTier(ctx context.Context, accessToken string) (projectID string, tier string, err error) {
	projectID, tier, _, err = s.request().fetchProjectAndTier(ctx, accessToken, false)
	return projectID, tier, err
}

func (s quotaRequest) fetchProjectAndTier(ctx context.Context, accessToken string, consumer bool) (projectID string, tier string, workingHost string, err error) {
	meta := map[string]interface{}{
		"metadata": map[string]string{
			"ideType": "ANTIGRAVITY",
		},
	}
	reqBody, _ := json.Marshal(meta)

	endpoints := s.orderedEndpoints("load", s.LoadProjectEndpoints, "")
	var lastErr error
	for i, ep := range endpoints {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		attemptCtx, cancel := s.attemptContext(ctx, i < len(endpoints)-1)
		var loadResp LoadProjectResponse
		err := s.doJSONPost(attemptCtx, ep, accessToken, reqBody, consumer, &loadResp)
		cancel()
		if err != nil {
			if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrForbidden) {
				return "", "", "", err
			}
			lastErr = err
			continue
		}

		s.recordSuccessfulEndpoint("load", ep)

		// Tier precedence: paidTier -> currentTier -> allowedTiers -> default FREE
		rawTier := combineTierFields(loadResp.PaidTier)
		if rawTier == "" {
			rawTier = combineTierFields(loadResp.CurrentTier)
		}
		if rawTier == "" {
			for _, t := range loadResp.AllowedTiers {
				if t.IsDefault || strings.Contains(strings.ToLower(t.ID), "free") {
					rawTier = combineTierFields(&t)
					break
				}
			}
		}

		tier = NormalizeSubscriptionTier(rawTier)
		return loadResp.ProjectID, tier, extractHostPrefix(ep), nil
	}

	return "", "FREE", "", lastErr
}

// FetchAvailableModels calls fetchAvailableModels across fallback endpoints.
func (s *QuotaService) FetchAvailableModels(ctx context.Context, accessToken string, projectID string) (*RawQuotaResponse, error) {
	return s.request().fetchAvailableModels(ctx, accessToken, projectID, "")
}

func (s quotaRequest) fetchAvailableModels(ctx context.Context, accessToken string, projectID string, hintHost string) (*RawQuotaResponse, error) {
	payload := map[string]interface{}{}
	if projectID != "" {
		payload["project"] = projectID
	}
	reqBody, _ := json.Marshal(payload)

	endpoints := s.orderedEndpoints("models", s.AvailableModelEndpoints, hintHost)
	var lastErr error
	for i, ep := range endpoints {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		attemptCtx, cancel := s.attemptContext(ctx, i < len(endpoints)-1)
		var rawResp RawQuotaResponse
		err := s.doJSONPost(attemptCtx, ep, accessToken, reqBody, projectID == consumerProject, &rawResp)
		cancel()
		if err != nil {
			if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrForbidden) {
				return nil, err
			}
			lastErr = err
			continue
		}

		s.recordSuccessfulEndpoint("models", ep)
		return &rawResp, nil
	}

	return nil, fmt.Errorf("all fetchAvailableModels endpoints failed: %w", lastErr)
}

// FetchQuotaSummary calls retrieveUserQuotaSummary across fallback endpoints.
func (s *QuotaService) FetchQuotaSummary(ctx context.Context, accessToken string, projectID string) ([]storage.QuotaGroup, error) {
	return s.request().fetchQuotaSummary(ctx, accessToken, projectID, "", false)
}

func (s quotaRequest) fetchQuotaSummary(ctx context.Context, accessToken string, projectID string, hintHost string, expectDual bool) ([]storage.QuotaGroup, error) {
	payload := map[string]interface{}{}
	if projectID != "" {
		payload["project"] = projectID
	}
	reqBody, _ := json.Marshal(payload)

	endpoints := s.orderedEndpoints("summary", s.QuotaSummaryEndpoints, hintHost)
	consumer := projectID == consumerProject
	var partial []storage.QuotaGroup
	var lastErr error
	for i, ep := range endpoints {
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		attemptCtx, cancel := s.attemptContext(ctx, i < len(endpoints)-1)
		var rawSummary RawQuotaSummaryResponse
		err := s.doJSONPost(attemptCtx, ep, accessToken, reqBody, consumer, &rawSummary)
		if !consumer && errors.Is(err, errSubscriptionTrack) {
			consumer = true
			err = s.doJSONPost(attemptCtx, ep, accessToken, reqBody, true, &rawSummary)
		}
		cancel()
		if err != nil {
			if partial != nil && !errors.Is(err, ErrUnauthorized) {
				return partial, nil
			}
			if errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrForbidden) {
				return nil, err
			}
			lastErr = err
			continue
		}

		groups := make([]storage.QuotaGroup, 0, len(rawSummary.Groups))
		for _, g := range rawSummary.Groups {
			buckets := make([]storage.QuotaBucket, 0, len(g.Buckets))
			for _, b := range g.Buckets {
				// Protobuf JSON can omit a zero fraction on an exhausted window.
				fraction := 0.0
				if b.RemainingFraction != nil {
					fraction = *b.RemainingFraction
				} else if b.ResetTime == "" && (b.BucketID == "" || b.Window == "") {
					continue
				}
				if (b.BucketID == "gemini-5h" || b.BucketID == "gemini-weekly") && !strings.Contains(strings.ToLower(g.DisplayName), "gemini") {
					g.DisplayName = "Gemini Models"
				}
				buckets = append(buckets, storage.QuotaBucket{
					BucketID:          b.BucketID,
					Window:            b.Window,
					RemainingFraction: fraction,
					ResetTime:         b.ResetTime,
					DisplayName:       b.DisplayName,
					Description:       b.Description,
				})
			}
			groups = append(groups, storage.QuotaGroup{
				DisplayName: g.DisplayName,
				Description: g.Description,
				Buckets:     buckets,
			})
		}
		// Some endpoints return HTTP 200 with only the third-party pool.
		// Check one alternative for personal Pro accounts before using the model fallback.
		if expectDual && consumer && !hasGeminiWindows(groups) {
			if partial != nil {
				return partial, nil
			}
			if i+1 < len(endpoints) {
				partial = groups
				continue
			}
		}
		s.recordSuccessfulEndpoint("summary", ep)
		return groups, nil
	}

	if partial != nil {
		return partial, nil
	}
	return nil, fmt.Errorf("all retrieveUserQuotaSummary endpoints failed: %w", lastErr)
}

// FetchCompleteQuota queries loadCodeAssist, and then concurrently queries
// retrieveUserQuotaSummary and fetchAvailableModels to synthesize a complete QuotaSnapshot.
func (s *QuotaService) FetchCompleteQuota(ctx context.Context, accessToken string, lastSnapshot *storage.QuotaSnapshot) (storage.QuotaSnapshot, error) {
	return s.FetchAccountQuota(ctx, accessToken, lastSnapshot, "", false)
}

// FetchAccountQuota keeps project selection local to one account, even in concurrent batches.
func (s *QuotaService) FetchAccountQuota(ctx context.Context, accessToken string, lastSnapshot *storage.QuotaSnapshot, cachedProject string, personal bool) (storage.QuotaSnapshot, error) {
	nowStr := time.Now().UTC().Format(time.RFC3339)

	// 1. Fetch project ID and tier
	if lastSnapshot != nil && lastSnapshot.ProjectID != "" {
		cachedProject = lastSnapshot.ProjectID
	}
	consumer := cachedProject == consumerProject || (cachedProject == "" && personal)
	request := s.request()
	projectID, tier, workingHost, err := request.fetchProjectAndTier(ctx, accessToken, consumer)
	if projectID == "" {
		projectID = cachedProject
		if projectID == "" && personal {
			projectID = consumerProject
		}
	}
	failed := func(err error) (storage.QuotaSnapshot, error) {
		snap := storage.QuotaSnapshot{ProjectID: projectID, SubscriptionTier: tier, RemainingPercentage: -1}
		if lastSnapshot != nil && lastSnapshot.LastRefreshedAt != "" {
			snap = *lastSnapshot
		}
		snap.ErrorMessage = "额度刷新失败，请稍后重试"
		if errors.Is(err, ErrUnauthorized) {
			snap.ErrorMessage = "账号授权已失效，请重新登录"
		}
		return snap, err
	}
	if err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return failed(ErrUnauthorized)
		}
		if errors.Is(err, ErrForbidden) {
			snap := storage.QuotaSnapshot{ProjectID: projectID, SubscriptionTier: "FREE", RemainingPercentage: -1}
			if lastSnapshot != nil {
				snap = *lastSnapshot
			}
			snap.IsForbidden = true
			snap.ErrorMessage = "账号受限 (403 Forbidden)"
			return snap, ErrForbidden
		}
		// If loadCodeAssist failed, use existing tier if present
		if lastSnapshot != nil && lastSnapshot.SubscriptionTier != "" {
			tier = lastSnapshot.SubscriptionTier
		} else {
			tier = "FREE"
		}
	}

	// 2 & 3. Fetch grouped quota summary and available models concurrently
	subCtx, subCancel := context.WithCancel(ctx)
	defer subCancel()

	var (
		groups     []storage.QuotaGroup
		summaryErr error
		modelsResp *RawQuotaResponse
		modelsErr  error
		wg         sync.WaitGroup
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		groups, summaryErr = request.fetchQuotaSummary(subCtx, accessToken, projectID, workingHost, tier == "PRO")
		if errors.Is(summaryErr, ErrUnauthorized) {
			subCancel()
		}
	}()
	go func() {
		defer wg.Done()
		modelsResp, modelsErr = request.fetchAvailableModels(subCtx, accessToken, projectID, workingHost)
		if errors.Is(modelsErr, ErrUnauthorized) {
			subCancel()
		}
	}()
	wg.Wait()

	if errors.Is(summaryErr, ErrUnauthorized) || errors.Is(modelsErr, ErrUnauthorized) {
		return failed(ErrUnauthorized)
	}

	if summaryErr != nil && (modelsErr != nil || (lastSnapshot != nil && len(lastSnapshot.Groups) > 0)) {
		return failed(summaryErr)
	}
	// A model-only response cannot replace a previously confirmed pair of windows.
	if lastSnapshot != nil && lastSnapshot.SubscriptionTier == tier && hasGeminiWindows(lastSnapshot.Groups) && !hasGeminiWindows(groups) {
		snap := *lastSnapshot
		snap.ErrorMessage = "Gemini 分组额度不完整，已保留上次刷新结果"
		return snap, errors.New(snap.ErrorMessage)
	}

	// 4. Parse models
	parsedModels := make([]storage.ModelQuota, 0)
	var gemini *storage.QuotaBucket
	hasModelQuota := false
	if modelsResp != nil && modelsResp.Models != nil {
		for name, m := range modelsResp.Models {
			nameLower := strings.ToLower(name)
			// Filter disabled
			if (m.Disabled != nil && *m.Disabled) || strings.Contains(nameLower, "-disabled") || strings.HasSuffix(nameLower, "_disabled") {
				continue
			}

			// Model-level fraction
			var modelPct *int
			var modelReset string
			if m.QuotaInfo != nil {
				modelReset = m.QuotaInfo.ResetTime
				fraction := m.QuotaInfo.RemainingFraction
				if fraction == nil && usableReset(modelReset) {
					fraction = new(float64)
				}
				if fraction != nil {
					hasModelQuota = true
					p := int(math.Round(*fraction * 100))
					modelPct = &p
					gemini = selectGeminiQuota(gemini, nameLower, *fraction, modelReset)
				}
			}

			// Group-level fallback
			var groupPct *int
			var groupReset string
			if len(groups) > 0 {
				matched := matchGroupForModel(nameLower, groups)
				if matched != nil {
					bucket := pickBestBucket(matched.Buckets)
					if bucket != nil {
						p := int(math.Round(bucket.RemainingFraction * 100))
						groupPct = &p
						groupReset = bucket.ResetTime
					}
				}
			}

			// Combine
			finalPct := 100
			finalReset := ""
			if modelPct != nil && groupPct != nil {
				if *modelPct <= 0 {
					finalPct = 0
					if modelReset != "" {
						finalReset = modelReset
					} else {
						finalReset = groupReset
					}
				} else {
					if *modelPct < *groupPct {
						finalPct = *modelPct
						finalReset = modelReset
					} else {
						finalPct = *groupPct
						finalReset = groupReset
					}
				}
			} else if modelPct != nil {
				finalPct = *modelPct
				finalReset = modelReset
			} else if groupPct != nil {
				finalPct = *groupPct
				finalReset = groupReset
			}

			disp := m.DisplayName
			if disp == "" {
				disp = name
			}

			parsedModels = append(parsedModels, storage.ModelQuota{
				Name:        name,
				DisplayName: disp,
				Percentage:  finalPct,
				ResetTime:   finalReset,
			})
		}
	}

	// Some PRO responses only include third-party windows. Use the actual model
	// quota after parsing so it never overrides individual model percentages.
	if gemini != nil {
		groups = fillGeminiGroup(groups, *gemini)
	}

	// 5. Compute account-level aggregate remaining percentage and reset time
	accountPct, accountReset := calculateAggregateQuota(groups, parsedModels)
	if accountPct < 0 || (!hasModelQuota && len(groups) == 0) {
		return failed(errors.New("未返回可用额度"))
	}
	if modelsErr != nil && lastSnapshot != nil {
		parsedModels = lastSnapshot.Models
	}

	snapshot := storage.QuotaSnapshot{
		ProjectID:           projectID,
		SubscriptionTier:    tier,
		RemainingPercentage: accountPct,
		ResetTime:           accountReset,
		LastRefreshedAt:     nowStr,
		Groups:              groups,
		Models:              parsedModels,
		IsForbidden:         false,
	}
	if summaryErr != nil {
		snapshot.ErrorMessage = "分组额度暂不可用，仅显示模型额度"
	}

	return snapshot, nil
}

func hasGeminiWindows(groups []storage.QuotaGroup) bool {
	for _, g := range groups {
		if !strings.Contains(strings.ToLower(g.DisplayName), "gemini") {
			continue
		}
		var five, week bool
		for _, b := range g.Buckets {
			five = five || b.Window == "5h" || b.BucketID == "gemini-5h"
			week = week || b.Window == "weekly" || b.Window == "7d" || b.BucketID == "gemini-weekly"
		}
		if five && week {
			return true
		}
	}
	return false
}

// Use the most restrictive Gemini text model. For tied values prefer the first
// known reset so the result is independent of Go map iteration order.
func selectGeminiQuota(current *storage.QuotaBucket, name string, fraction float64, reset string) *storage.QuotaBucket {
	if !strings.HasPrefix(name, "gemini-") || strings.Contains(name, "image") ||
		strings.Contains(name, "banana") || strings.Contains(name, "argon") {
		return current
	}
	if current != nil {
		if fraction > current.RemainingFraction {
			return current
		}
		if fraction == current.RemainingFraction && (reset == "" || (current.ResetTime != "" && current.ResetTime <= reset)) {
			return current
		}
	}
	return &storage.QuotaBucket{BucketID: "gemini-model", Window: "model", DisplayName: "模型剩余额度", RemainingFraction: fraction, ResetTime: reset}
}

func usableReset(value string) bool {
	t, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && t.Unix() > 0
}

func fillGeminiGroup(groups []storage.QuotaGroup, b storage.QuotaBucket) []storage.QuotaGroup {
	for i := range groups {
		g := &groups[i]
		if strings.Contains(strings.ToLower(g.DisplayName), "gemini") {
			if len(g.Buckets) == 0 {
				g.Buckets = []storage.QuotaBucket{b}
			}
			return groups
		}
	}
	return append([]storage.QuotaGroup{{DisplayName: "Gemini Models", Buckets: []storage.QuotaBucket{b}}}, groups...)
}

// matchGroupForModel finds the best matching group for a model name.
func matchGroupForModel(modelName string, groups []storage.QuotaGroup) *storage.QuotaGroup {
	isArgon := strings.Contains(modelName, "argon")
	isClaudeOrGPT := !isArgon && (strings.HasPrefix(modelName, "claude") || strings.HasPrefix(modelName, "gpt"))

	for i := range groups {
		g := &groups[i]
		gName := strings.ToLower(g.DisplayName)
		hasArgon := strings.Contains(gName, "argon")
		if !hasArgon {
			for _, b := range g.Buckets {
				if strings.Contains(strings.ToLower(b.BucketID), "argon") || strings.Contains(strings.ToLower(b.DisplayName), "argon") {
					hasArgon = true
					break
				}
			}
		}

		if isArgon {
			if hasArgon {
				return g
			}
			continue
		}
		if hasArgon {
			continue
		}

		isClaudeGroup := strings.Contains(gName, "claude") || strings.Contains(gName, "gpt") || strings.Contains(gName, "3p")
		if isClaudeOrGPT && isClaudeGroup {
			return g
		}
		if !isClaudeOrGPT && !isClaudeGroup {
			return g
		}
	}

	if isArgon && len(groups) > 0 {
		// Fallback to first non-claude group
		for i := range groups {
			gName := strings.ToLower(groups[i].DisplayName)
			if !strings.Contains(gName, "claude") && !strings.Contains(gName, "gpt") {
				return &groups[i]
			}
		}
	}

	return nil
}

// pickBestBucket selects the most restrictive / relevant bucket between 5h and weekly.
func pickBestBucket(buckets []storage.QuotaBucket) *storage.QuotaBucket {
	if len(buckets) == 0 {
		return nil
	}

	var bucket5h, bucketWeekly *storage.QuotaBucket
	for i := range buckets {
		b := &buckets[i]
		win := strings.ToLower(b.Window + " " + b.BucketID)
		if strings.Contains(win, "5h") || strings.Contains(win, "hour") {
			bucket5h = b
		}
		if strings.Contains(win, "week") || strings.Contains(win, "7d") {
			bucketWeekly = b
		}
	}

	if bucket5h != nil && bucketWeekly != nil {
		if bucketWeekly.RemainingFraction <= 0.001 {
			return bucketWeekly
		}
		if bucket5h.RemainingFraction < bucketWeekly.RemainingFraction {
			return bucket5h
		}
		return bucketWeekly
	}
	if bucket5h != nil {
		return bucket5h
	}
	if bucketWeekly != nil {
		return bucketWeekly
	}
	return &buckets[0]
}

// calculateAggregateQuota computes overall percentage (0-100 or -1 if unknown) and earliest reset time.
func calculateAggregateQuota(groups []storage.QuotaGroup, models []storage.ModelQuota) (int, string) {
	// If groups are present, use the most constrained group bucket
	minFraction := 1.0
	resetTime := ""
	foundBucket := false

	for _, g := range groups {
		for _, b := range g.Buckets {
			foundBucket = true
			if b.RemainingFraction < minFraction {
				minFraction = b.RemainingFraction
				resetTime = b.ResetTime
			} else if b.RemainingFraction == minFraction && resetTime == "" && b.ResetTime != "" {
				resetTime = b.ResetTime
			}
		}
	}

	if foundBucket {
		pct := int(math.Round(minFraction * 100))
		return pct, resetTime
	}

	// Fallback to model quotas
	if len(models) > 0 {
		minPct := 100
		for _, m := range models {
			if m.Percentage < minPct {
				minPct = m.Percentage
				resetTime = m.ResetTime
			}
		}
		return minPct, resetTime
	}

	return -1, ""
}
