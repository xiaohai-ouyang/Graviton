package telecom

import (
	"errors"

	"graviton/internal/storage"
)

const (
	CarrierBroadnet = "broadnet"
	CarrierTelecom  = "telecom"
	CarrierUnicom   = "unicom"
	CarrierMobile   = "mobile"

	SMSCooldownSeconds = 60
)

var (
	ErrAuthExpired        = errors.New("carrier session expired")
	ErrInvalidCode        = errors.New("sms login rejected")
	ErrInvalidSecret      = errors.New("invalid login credential")
	ErrDeviceVerification = errors.New("device verification required")
	ErrPhoneMismatch      = errors.New("session phone mismatch")
	ErrCannotConnect      = errors.New("carrier unreachable")
	ErrProtocolError      = errors.New("carrier protocol mismatch")
	ErrCarrierRejected    = errors.New("carrier rejected request")
	ErrUnsupportedCarrier = errors.New("carrier not yet supported")
)

// CarrierInfo describes a supported or planned Chinese mobile carrier.
type CarrierInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ShortName   string `json:"shortName"`
	Supported   bool   `json:"supported"`
	AuthType    string `json:"authType"`
	Description string `json:"description"`
}

// AccountDisplay is the sanitized frontend projection for a telecom phone account.
// Raw session IDs, tokens, and cookies are never included.
type AccountDisplay struct {
	ID          string                       `json:"id"`
	Carrier     string                       `json:"carrier"`
	Name        string                       `json:"name"`
	Phone       string                       `json:"phone"`
	PhoneMasked string                       `json:"phoneMasked"`
	CreatedAt   string                       `json:"createdAt"`
	Usage       storage.TelecomUsageSnapshot `json:"usage"`
}

// SMSRequestResult returns the active cooldown window after requesting an SMS code.
type SMSRequestResult struct {
	Carrier         string `json:"carrier"`
	PhoneMasked     string `json:"phoneMasked"`
	CooldownSeconds int    `json:"cooldownSeconds"`
}

// BatchRefreshResult summarizes a single account outcome during concurrent refresh.
type BatchRefreshResult struct {
	AccountID string          `json:"accountId"`
	Carrier   string          `json:"carrier"`
	Label     string          `json:"label"`
	Success   bool            `json:"success"`
	Account   *AccountDisplay `json:"account,omitempty"`
	Error     string          `json:"error,omitempty"`
}
