package cred

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const (
	TargetPrefixTelecom    = "Graviton/Telecom/"
	DefaultTelecomUserName = "telecom"
	maxTelecomBlobSize     = 5 * 512 // CRED_MAX_CREDENTIAL_BLOB_SIZE, wincred.h
)

// TelecomCredentialPayload stores carrier session secrets securely inside Windows Credential Manager.
// Raw session IDs, tokens, or cookies must never be persisted to TOML or exposed to the frontend.
type TelecomCredentialPayload struct {
	Channel      string `json:"channel,omitempty"`
	Carrier      string `json:"carrier"`
	SessionID    string `json:"session_id,omitempty"`
	Token        string `json:"token,omitempty"`
	Cookie       string `json:"cookie,omitempty"`
	ProvinceCode string `json:"province_code,omitempty"`
	CityCode     string `json:"city_code,omitempty"`
}

// BuildTelecomTarget returns the Windows Credential Manager target string for a telecom account.
func BuildTelecomTarget(accountID string) string {
	return TargetPrefixTelecom + accountID
}

// ReadTelecomCredential reads a telecom credential from Windows Credential Manager.
func ReadTelecomCredential(accountID string) (*TelecomCredentialPayload, error) {
	raw, err := ReadRaw(BuildTelecomTarget(accountID))
	if err != nil {
		return nil, err
	}
	return decodeTelecomCredential(raw)
}

func decodeTelecomCredential(raw []byte) (*TelecomCredentialPayload, error) {
	if bytes.HasPrefix(raw, []byte{0x1f, 0x8b}) {
		z, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		raw, err = io.ReadAll(io.LimitReader(z, 64<<10))
		if err != nil {
			return nil, err
		}
	}
	var payload TelecomCredentialPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse telecom credential JSON: %w", err)
	}
	return &payload, nil
}

// WriteTelecomCredential writes a telecom credential into Windows Credential Manager.
func WriteTelecomCredential(accountID string, payload *TelecomCredentialPayload) error {
	if payload == nil {
		return fmt.Errorf("telecom credential payload is nil")
	}
	if strings.TrimSpace(payload.SessionID) == "" &&
		strings.TrimSpace(payload.Token) == "" &&
		strings.TrimSpace(payload.Cookie) == "" {
		return fmt.Errorf("telecom credential secret is empty")
	}
	data, err := encodeTelecomCredential(payload)
	if err != nil {
		return err
	}
	return WriteRaw(BuildTelecomTarget(accountID), DefaultTelecomUserName, data)
}

// Keep existing JSON entries readable. Compress long web sessions to fit in a
// single Windows credential so replacement and removal remain atomic.
func encodeTelecomCredential(payload *TelecomCredentialPayload) ([]byte, error) {
	data, err := json.Marshal(payload)
	if err != nil || len(data) <= maxTelecomBlobSize {
		return data, err
	}
	if len(data) <= 64<<10 {
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		if _, err := z.Write(data); err != nil {
			return nil, err
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
		if buf.Len() <= maxTelecomBlobSize {
			return buf.Bytes(), nil
		}
	}
	return nil, fmt.Errorf("会话过长，无法存入 Windows 凭据管理器，请仅提供登录所需的凭据")
}

// DeleteTelecomCredential removes a telecom credential from Windows Credential Manager.
func DeleteTelecomCredential(accountID string) error {
	return DeleteRaw(BuildTelecomTarget(accountID))
}
