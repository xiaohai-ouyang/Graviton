package cred

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	TargetPrefixMiniMax    = "Graviton/MiniMax/"
	DefaultMiniMaxUserName = "minimax"
)

// MiniMaxCredentialPayload represents a MiniMax API key stored securely
// inside Windows Credential Manager.
type MiniMaxCredentialPayload struct {
	APIKey string `json:"api_key"`
}

// BuildMiniMaxTarget returns the Windows Credential Manager target string for a MiniMax account.
func BuildMiniMaxTarget(accountID string) string {
	return TargetPrefixMiniMax + accountID
}

// ReadMiniMaxCredential reads a MiniMax credential from Windows Credential Manager.
func ReadMiniMaxCredential(accountID string) (*MiniMaxCredentialPayload, error) {
	raw, err := ReadRaw(BuildMiniMaxTarget(accountID))
	if err != nil {
		return nil, err
	}
	var payload MiniMaxCredentialPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse minimax credential JSON: %w", err)
	}
	return &payload, nil
}

// WriteMiniMaxCredential writes a MiniMax credential into Windows Credential Manager.
func WriteMiniMaxCredential(accountID string, payload *MiniMaxCredentialPayload) error {
	if payload == nil || strings.TrimSpace(payload.APIKey) == "" {
		return fmt.Errorf("minimax api key is empty")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to serialize minimax credential payload: %w", err)
	}
	return WriteRaw(BuildMiniMaxTarget(accountID), DefaultMiniMaxUserName, data)
}

// DeleteMiniMaxCredential removes a MiniMax credential from Windows Credential Manager.
func DeleteMiniMaxCredential(accountID string) error {
	return DeleteRaw(BuildMiniMaxTarget(accountID))
}
