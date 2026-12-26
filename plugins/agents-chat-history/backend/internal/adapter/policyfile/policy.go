// Package policyfile stores the confirmed retention setting in the plugin's device directory.
package policyfile

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
)

type Store struct {
	path string
}

type setting struct {
	Unit  string `json:"unit"`
	Count int    `json:"count"`
}

func New(directory string) Store {
	return Store{path: filepath.Join(directory, "retention.json")}
}

func CreateToken() string {
	return rand.Text()
}

func ReportRefreshError(err error) {
	slog.Warn("chat retention refresh failed", "error", err)
}

// ReportSkippedChat names a chat whose record cannot be read, so its retention period is not applied.
func ReportSkippedChat(vaultID, chatID string, err error) {
	slog.Warn("chat record cannot be read", "vault", vaultID, "chat", chatID, "error", err)
}

func (s Store) Read() (retention.Policy, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return retention.Policy{}, nil
	}
	if err != nil {
		return retention.Policy{}, err
	}
	var saved setting
	if err := json.Unmarshal(data, &saved); err != nil {
		return retention.Policy{}, err
	}
	policy, err := retention.ReadPolicy(saved.Unit, saved.Count)
	unit, count := policy.GetSetting()
	if err != nil || saved.Unit != unit || saved.Count != count {
		return retention.Policy{}, retention.ErrInvalidPolicy
	}
	return policy, nil
}

func (s Store) Save(ctx context.Context, policy retention.Policy) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	unit, count := policy.GetSetting()
	data, err := json.Marshal(setting{Unit: unit, Count: count})
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".retention-*")
	if err != nil {
		return err
	}
	if err := writeSetting(file, data); err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	if err := os.Rename(file.Name(), s.path); err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}

func writeSetting(file *os.File, data []byte) error {
	_, err := file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}
