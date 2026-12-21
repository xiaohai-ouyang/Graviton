package cred

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

type entryStore struct {
	read   func(string) ([]byte, string, error)
	write  func(string, string, []byte) error
	remove func(string) error
}

var systemEntries = entryStore{readEntry, WriteRaw, DeleteRaw}

// The previous value lives only in memory. Never undo another writer's update.
func (s entryStore) replace(target, user string, data []byte) (func() error, error) {
	before, oldUser, err := s.read(target)
	missing := errors.Is(err, ErrNotFound)
	if err != nil && !missing {
		return nil, err
	}
	if err := s.write(target, user, data); err != nil {
		return nil, err
	}
	return func() error {
		current, _, err := s.read(target)
		if missing && errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if err == nil && !bytes.Equal(current, data) {
			if !missing && bytes.Equal(current, before) {
				return nil
			}
			return errors.New("凭据已被其他进程修改，未覆盖新值")
		}
		if missing {
			return s.remove(target)
		}
		return s.write(target, oldUser, before)
	}, nil
}

// SaveAccountWithCredential commits the account list only after the final
// credential has been written. Never delete the separate legacy namespace.
func SaveAccountWithCredential(id string, p *CredentialPayload, save func() error) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	undo, err := systemEntries.replace(BuildAccountTarget(id), accountUser(p), data)
	if err != nil {
		return fmt.Errorf("保存账号凭据失败: %w", err)
	}
	if err := save(); err != nil {
		if restoreErr := undo(); restoreErr != nil {
			return fmt.Errorf("%w；恢复原凭据失败: %v", err, restoreErr)
		}
		return err
	}
	return nil
}
