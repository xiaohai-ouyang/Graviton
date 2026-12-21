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

// The session marker selects the active slot. credential-user-scope is only a cache.
func activeClientTarget() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	_, err = os.Stat(filepath.Join(home, ".gemini", "antigravity-unified-session"))
	if errors.Is(err, os.ErrNotExist) {
		return TargetGeminiAntigravity, nil
	}
	if err != nil {
		return "", fmt.Errorf("无法检查 Antigravity 会话标记: %w", err)
	}
	return unifiedTarget, nil
}

func ReadClientCredential() (*CredentialPayload, error) {
	target, err := activeClientTarget()
	if err != nil {
		return nil, err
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
	data, encoded, err := decodeUnified(raw)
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
	data, err = json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	if encoded {
		data = []byte(keyringPrefix + base64.StdEncoding.EncodeToString(data))
	}
	return data, nil
}

// Prepare the update before closing the client, then use the same slot throughout.
type ClientUpdate struct {
	target, user string
	data         []byte
	undo         func() error
}

func PrepareClientUpdate(p *CredentialPayload) (*ClientUpdate, error) {
	target, err := activeClientTarget()
	if err != nil {
		return nil, err
	}
	update := &ClientUpdate{target: target, user: DefaultUserName}
	if target == unifiedTarget {
		raw, err := ReadRaw(target)
		if err != nil {
			return nil, errors.New("无法读取 Antigravity 统一会话，请先在客户端重新登录")
		}
		update.user = unifiedUser
		update.data, err = mergeUnified(raw, p)
		if err != nil {
			return nil, err
		}
	} else {
		update.data, err = json.Marshal(p)
		if err != nil {
			return nil, err
		}
	}
	return update, nil
}

func (u *ClientUpdate) Apply() error {
	target, err := activeClientTarget()
	if err != nil {
		return err
	}
	if target != u.target {
		return errors.New("Antigravity 会话模式已变化，请重试")
	}
	u.undo, err = systemEntries.replace(u.target, u.user, u.data)
	if err != nil {
		return fmt.Errorf("写入 Antigravity 凭据失败: %w", err)
	}
	actual, _, err := systemEntries.read(u.target)
	if err != nil || !bytes.Equal(actual, u.data) {
		return errors.New("凭据写入后回读校验失败")
	}
	return nil
}

func (u *ClientUpdate) Rollback() error {
	if u.undo == nil {
		return nil
	}
	return u.undo()
}
