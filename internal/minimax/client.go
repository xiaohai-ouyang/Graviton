package minimax

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"graviton/internal/storage"
)

const (
	primaryModelName      = "MiniMax-M*"
	fallbackModelName     = "general"
	percentMatchTolerance = 1.0
)

// Client calls the official MiniMax M Plan quota API.
type Client struct {
	httpClient *http.Client
	baseURL    string // test override; empty means resolve from the account region
	now        func() time.Time
}

// NewClient constructs a MiniMax HTTP client.
func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{
		httpClient: httpClient,
		now:        time.Now,
	}
}

type quotaAPIResponse struct {
	BaseResp struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
	} `json:"base_resp"`
	ModelRemains []quotaModelRemain `json:"model_remains"`
}

type quotaModelRemain struct {
	ModelName   string `json:"model_name"`
	StartTime   int64  `json:"start_time"`
	EndTime     int64  `json:"end_time"`
	RemainsTime int64  `json:"remains_time"`

	IntervalTotal            int      `json:"current_interval_total_count"`
	IntervalUsage            int      `json:"current_interval_usage_count"`
	IntervalRemainingPercent *float64 `json:"current_interval_remaining_percent"`
	IntervalStatus           *int     `json:"current_interval_status"`

	WeeklyTotal            int      `json:"current_weekly_total_count"`
	WeeklyUsage            int      `json:"current_weekly_usage_count"`
	WeeklyRemainingPercent *float64 `json:"current_weekly_remaining_percent"`
	WeeklyStatus           *int     `json:"current_weekly_status"`

	WeeklyStartTime     int64 `json:"weekly_start_time"`
	WeeklyEndTime       int64 `json:"weekly_end_time"`
	WeeklyRemainsTime   int64 `json:"weekly_remains_time"`
	WeeklyBoostPermille *int  `json:"weekly_boost_permille"`
}

// FetchQuota queries GET /v1/token_plan/remains and projects the primary text model
// into a two-window snapshot (5-hour interval + weekly).
func (c *Client) FetchQuota(ctx context.Context, apiKey string, region string) (*storage.MiniMaxQuotaSnapshot, error) {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return nil, ErrAuthInvalid
	}

	base := c.baseURL
	if base == "" {
		resolved, err := BaseURLForRegion(region)
		if err != nil {
			return nil, err
		}
		base = resolved
	}

	endpoint := strings.TrimRight(base, "/") + QuotaEndpointPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("构造请求失败: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 MiniMax 接口失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 MiniMax 响应失败: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, ErrAuthInvalid
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateBody(body))
	}

	var parsed quotaAPIResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("解析额度响应失败: %w", err)
	}

	// MiniMax always answers 200 and reports failures inside base_resp.
	if parsed.BaseResp.StatusCode != 0 {
		if parsed.BaseResp.StatusCode == 1004 || looksLikeAuthFailure(parsed.BaseResp.StatusMsg) {
			return nil, ErrAuthInvalid
		}
		msg := strings.TrimSpace(parsed.BaseResp.StatusMsg)
		if msg == "" {
			msg = "未知错误"
		}
		return nil, fmt.Errorf("接口返回错误 %d: %s", parsed.BaseResp.StatusCode, msg)
	}

	model, err := pickPrimaryModel(parsed.ModelRemains)
	if err != nil {
		return nil, err
	}

	return buildSnapshot(model, c.now), nil
}

// pickPrimaryModel selects the primary text model: exact "MiniMax-M*" first, then the
// China-region "general" label. Anything else is reported with the names actually seen.
func pickPrimaryModel(models []quotaModelRemain) (*quotaModelRemain, error) {
	if len(models) == 0 {
		return nil, fmt.Errorf("%w（响应中 model_remains 为空）", ErrNoPrimaryModel)
	}
	for i := range models {
		if strings.TrimSpace(models[i].ModelName) == primaryModelName {
			return &models[i], nil
		}
	}
	for i := range models {
		if strings.TrimSpace(models[i].ModelName) == fallbackModelName {
			return &models[i], nil
		}
	}
	names := make([]string, 0, len(models))
	for _, m := range models {
		names = append(names, strings.TrimSpace(m.ModelName))
	}
	return nil, fmt.Errorf("%w（实际返回的 model_name: %s）", ErrNoPrimaryModel, strings.Join(names, ", "))
}

func buildSnapshot(model *quotaModelRemain, now func() time.Time) *storage.MiniMaxQuotaSnapshot {
	interval := buildWindow(model.IntervalTotal, model.IntervalUsage, model.IntervalRemainingPercent, model.IntervalStatus, model.EndTime)
	weekly := buildWindow(model.WeeklyTotal, model.WeeklyUsage, model.WeeklyRemainingPercent, model.WeeklyStatus, model.WeeklyEndTime)
	weeklyBoost := 0
	if model.WeeklyBoostPermille != nil {
		weeklyBoost = *model.WeeklyBoostPermille
	}

	return &storage.MiniMaxQuotaSnapshot{
		ModelName:           strings.TrimSpace(model.ModelName),
		Interval:            interval,
		Weekly:              weekly,
		WeeklyBoostPermille: weeklyBoost,
		NotInPlan:           interval.TotalCount == 0 && weekly.TotalCount == 0 && interval.Status == 3,
		LastRefreshedAt:     now().UTC().Format(time.RFC3339),
	}
}

func buildWindow(total int, usage int, remainingPercent *float64, status *int, resetAtMs int64) storage.MiniMaxQuotaWindow {
	window := storage.MiniMaxQuotaWindow{TotalCount: total}
	if status != nil {
		window.Status = *status
	}
	if resetAtMs > 0 {
		window.ResetAt = time.UnixMilli(resetAtMs).UTC().Format(time.RFC3339)
	}

	used, remaining, ok := resolveQuotaCounts(usage, total, remainingPercent)
	if !ok {
		return window
	}
	window.UsedCount = used
	window.RemainingCount = remaining
	window.RemainingPercent = float64(remaining) / float64(total) * 100
	window.HasCounts = true
	return window
}

// resolveQuotaCounts mirrors the official CLI: `*_usage_count` has meant both
// "remaining" (older responses) and "used" (newer ones). When the server also returns an
// explicit remaining percentage, pick the interpretation that agrees with it; otherwise
// keep the legacy "usage_count is remaining" reading.
func resolveQuotaCounts(reportedCount int, total int, remainingPercent *float64) (used int, remaining int, ok bool) {
	if total <= 0 || reportedCount < 0 || reportedCount > total {
		return 0, 0, false
	}

	remaining = reportedCount

	if remainingPercent != nil && !math.IsNaN(*remainingPercent) && !math.IsInf(*remainingPercent, 0) {
		asRemaining := float64(reportedCount) / float64(total) * 100
		asUsed := float64(total-reportedCount) / float64(total) * 100
		remainingDistance := math.Abs(asRemaining - *remainingPercent)
		usedDistance := math.Abs(asUsed - *remainingPercent)

		if math.Min(remainingDistance, usedDistance) > percentMatchTolerance {
			return 0, 0, false
		}
		if usedDistance < remainingDistance {
			remaining = total - reportedCount
		}
	}

	return total - remaining, remaining, true
}

func looksLikeAuthFailure(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "login fail") ||
		strings.Contains(lower, "api secret key") ||
		strings.Contains(lower, "unauthorized") ||
		strings.Contains(lower, "invalid api key")
}

func truncateBody(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if len(trimmed) > 200 {
		return trimmed[:200] + "..."
	}
	return trimmed
}
