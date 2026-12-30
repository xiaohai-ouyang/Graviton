package cred

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	unifiedUser   = "antigravity-unified"
	unifiedTarget = "gemini:" + unifiedUser
	keyringPrefix = "go-keyring-base64:"
)

func sessionMarker() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".gemini", "antigravity-unified-session"), nil
}

// Passive reads must not activate a new session or select a stale slot.
func activeClientTarget() (string, error) {
	marker, err := sessionMarker()
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(marker)
	if errors.Is(err, os.ErrNotExist) {
		return TargetGeminiAntigravity, nil
	}
	if err != nil {
		return "", fmt.Errorf("无法检查 Antigravity 会话标记: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("Antigravity 统一会话标记不是普通文件")
	}
	return unifiedTarget, nil
}

func ReadClientCredential() (*CredentialPayload, error) {
	return readClientCredential(false)
}

func readClientCredential(requireUnified bool) (*CredentialPayload, error) {
	target, err := activeClientTarget()
	if err != nil {
		return nil, err
	}
	if requireUnified && target != unifiedTarget {
		return nil, errors.New("Antigravity 已退出统一会话")
	}
	c, err := ReadCredential(target)
	if target == unifiedTarget && (err != nil || c.Token.RefreshToken == "") {
		return nil, errors.New("无法读取 Antigravity 统一会话，请先在客户端重新登录")
	}
	return c, err
}

func decodeUnified(raw []byte) ([]byte, bool, error) {
	raw = bytes.TrimSpace(raw)
	if rest, ok := bytes.CutPrefix(raw, []byte(keyringPrefix)); ok {
		data, err := base64.StdEncoding.DecodeString(string(rest))
		return data, true, err
	}
	return raw, false, nil
}

// Merge only the account fields. Keep client-owned metadata at both levels.
func mergeUnified(raw []byte, p *CredentialPayload) ([]byte, error) {
	data, _, err := decodeUnified(raw)
	if err != nil {
		return nil, err
	}
	var obj map[string]json.RawMessage
	var token map[string]json.RawMessage
	if json.Unmarshal(data, &obj) != nil || json.Unmarshal(obj["token"], &token) != nil || token == nil {
		return nil, errors.New("无法识别 Antigravity 统一凭据格式")
	}
	fields, err := json.Marshal(p.Token)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(fields, &token); err != nil {
		return nil, err
	}
	obj["token"], err = json.Marshal(token)
	if err != nil {
		return nil, err
	}
	obj["id_token_email"], _ = json.Marshal(p.IDTokenEmail)
	if p.IDToken == "" {
		delete(obj, "id_token")
	} else {
		obj["id_token"], _ = json.Marshal(p.IDToken)
	}
	// Windows reads UTF-8 JSON, even when an older writer used a wrapper.
	return json.Marshal(obj)
}

// Both desktop slots must refer to the same account when the user reopens the app.
type ClientUpdate struct {
	payload CredentialPayload
	unified bool
	undo    []func() error
}

// Do not mistake the fallback entry for a successful sign-in after logout.
func (u *ClientUpdate) ReadActive() (*CredentialPayload, error) {
	return readClientCredential(u.unified)
}

func PrepareClientUpdate(p *CredentialPayload, needsUnified bool) (*ClientUpdate, error) {
	target, err := activeClientTarget()
	if err != nil {
		return nil, err
	}
	update := &ClientUpdate{payload: *p, unified: needsUnified || target == unifiedTarget}
	if update.payload.Token.TokenType == "" {
		update.payload.Token.TokenType = "Bearer"
	}
	if update.payload.AuthMethod == "" {
		update.payload.AuthMethod = "consumer"
	}
	// Check format and access before closing the desktop. Re-read on Apply
	// because the old client can persist updated metadata as it shuts down.
	if update.unified {
		if _, err := update.unifiedData(); err != nil {
			return nil, err
		}
	}
	return update, nil
}

func (u *ClientUpdate) unifiedData() ([]byte, error) {
	raw, _, err := systemEntries.read(unifiedTarget)
	if errors.Is(err, ErrNotFound) {
		raw = []byte(`{"auth_method":"consumer","unified":true,"token":{}}`)
	} else if err != nil {
		return nil, fmt.Errorf("无法读取 Antigravity 统一会话: %w", err)
	}
	return mergeUnified(raw, &u.payload)
}

func (u *ClientUpdate) writeVerified(target, user string, data []byte) error {
	undo, err := systemEntries.replace(target, user, data)
	if err != nil {
		return fmt.Errorf("写入 Antigravity 凭据失败: %w", err)
	}
	u.undo = append(u.undo, undo)
	actual, _, err := systemEntries.read(target)
	if err != nil || !bytes.Equal(actual, data) {
		return errors.New("凭据写入后回读校验失败")
	}
	return nil
}

func (u *ClientUpdate) Apply() error {
	target, err := activeClientTarget()
	if err != nil {
		return err
	}
	if !u.unified && target == unifiedTarget {
		return errors.New("Antigravity 会话模式已变化，请重试")
	}
	data, err := json.Marshal(&u.payload)
	if err != nil {
		return err
	}
	if u.unified {
		unified, err := u.unifiedData()
		if err != nil {
			return err
		}
		if err := u.writeVerified(unifiedTarget, unifiedUser, unified); err != nil {
			return err
		}
	}
	if err := u.writeVerified(TargetGeminiAntigravity, DefaultUserName, data); err != nil {
		return err
	}
	if !u.unified || target == unifiedTarget {
		return nil
	}
	// Activate only after both readbacks. Never truncate a client-owned marker.
	marker, err := sessionMarker()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(marker), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(marker, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("创建统一会话标记失败: %w", err)
	}
	created, statErr := file.Stat()
	closeErr := file.Close()
	u.undo = append(u.undo, func() error {
		now, err := os.Lstat(marker)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil || created == nil || !os.SameFile(created, now) || now.Size() != 0 {
			return errors.New("会话标记已变化，未删除")
		}
		return os.Remove(marker)
	})
	return errors.Join(statErr, closeErr)
}

func (u *ClientUpdate) Rollback() error {
	var errs []error
	for i := len(u.undo) - 1; i >= 0; i-- {
		errs = append(errs, u.undo[i]())
	}
	u.undo = nil
	return errors.Join(errs...)
}
