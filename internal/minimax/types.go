package minimax

import (
	"errors"
	"fmt"
	"strings"

	"graviton/internal/storage"
)

const (
	DefaultBaseURLGlobal = "https://www.minimax.io"
	DefaultBaseURLChina  = "https://www.minimaxi.com"

	RegionGlobal = "global"
	RegionChina  = "china"

	// QuotaEndpointPath is the official M Plan (Token Plan) usage endpoint.
	QuotaEndpointPath = "/v1/token_plan/remains"
)

var (
	// ErrAuthInvalid indicates the API key was rejected by MiniMax.
	ErrAuthInvalid = errors.New("minimax api key invalid or unauthorized")
	// ErrNoPrimaryModel indicates the response carried no primary text-model entry.
	ErrNoPrimaryModel = errors.New("minimax primary model not found")
)

// NormalizeRegion lowercases and trims a region, defaulting empty input to global.
func NormalizeRegion(region string) string {
	s := strings.ToLower(strings.TrimSpace(region))
	if s == "" {
		return RegionGlobal
	}
	return s
}

// BaseURLForRegion resolves the API base URL for a stored account region.
// Keys are region bound, so the base URL must follow the account's region.
func BaseURLForRegion(region string) (string, error) {
	switch NormalizeRegion(region) {
	case RegionGlobal:
		return DefaultBaseURLGlobal, nil
	case RegionChina:
		return DefaultBaseURLChina, nil
	}
	return "", fmt.Errorf("unsupported minimax region %q", region)
}

// IsMPlanKey reports whether the key looks like an M Plan subscription key (sk-cp-...).
func IsMPlanKey(apiKey string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(apiKey)), "sk-cp")
}

// IsPayAsYouGoKey reports whether the key looks like a pay-as-you-go key (sk-api-...).
// Such keys have no M Plan quota: the official CLI routes them to the account balance
// endpoint instead, which this version does not implement.
func IsPayAsYouGoKey(apiKey string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(apiKey)), "sk-api")
}

// AccountDisplay is the sanitized frontend projection for a MiniMax account (no raw API key).
type AccountDisplay struct {
	ID         string                       `json:"id"`
	Name       string                       `json:"name"`
	KeyPreview string                       `json:"keyPreview"`
	Region     string                       `json:"region"`
	CreatedAt  string                       `json:"createdAt"`
	Quota      storage.MiniMaxQuotaSnapshot `json:"quota"`
}

// BatchRefreshResult summarizes a single account outcome during concurrent refresh.
type BatchRefreshResult struct {
	AccountID string          `json:"accountId"`
	Label     string          `json:"label"`
	Success   bool            `json:"success"`
	Account   *AccountDisplay `json:"account,omitempty"`
	Error     string          `json:"error,omitempty"`
}
