package config

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

const backendName = "config"

type Backend struct {
	simulate   bool
	backupRoot string
	mu         sync.Mutex
	backups    map[string][]byte
}

func New() *Backend {
	return &Backend{
		simulate:   os.Getenv("SYSMGR_SIMULATE_CONFIG") == "1",
		backupRoot: defaultBackupRoot(),
		backups:    make(map[string][]byte),
	}
}

func NewSimulated() *Backend {
	return &Backend{simulate: true, backupRoot: defaultBackupRoot(), backups: make(map[string][]byte)}
}

func defaultBackupRoot() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "sysmanager", "backups", "config")
}

func (b *Backend) Name() string {
	return backendName
}

func (b *Backend) CanHandle(act transaction.Action) bool {
	return act.Type == transaction.ActionModifyConfig || act.Type == transaction.ActionSemanticConfig
}

func (b *Backend) NewAction(act transaction.Action) (transaction.ActionHandler, error) {
	switch act.Type {
	case transaction.ActionModifyConfig:
		return &modifyConfigAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	case transaction.ActionSemanticConfig:
		return &semanticAction{
			BaseAction: transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params},
			b:          b,
		}, nil
	}
	return nil, fmt.Errorf("config: unsupported action type %s", act.Type)
}

func computeContent(current, param []byte, operation string) ([]byte, error) {
	switch operation {
	case "replace":
		return param, nil
	case "append":
		if len(current) == 0 {
			return param, nil
		}
		result := make([]byte, 0, len(current)+1+len(param))
		result = append(result, current...)
		result = append(result, '\n')
		result = append(result, param...)
		return result, nil
	case "remove":
		if len(current) == 0 {
			return current, nil
		}
		lines := strings.Split(string(current), "\n")
		var kept []string
		for _, line := range lines {
			if !strings.Contains(line, string(param)) {
				kept = append(kept, line)
			}
		}
		return []byte(strings.Join(kept, "\n")), nil
	default:
		return nil, fmt.Errorf("unsupported operation %q", operation)
	}
}


func (b *Backend) storeBackup(path string, content []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.backups[path] = content
}

func (b *Backend) readBackup(path string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	content, ok := b.backups[path]
	if !ok {
		return nil, fmt.Errorf("no backup found for %s", path)
	}
	return content, nil
}

func (b *Backend) backupFile(path string, content []byte) error {
	backupDir := filepath.Join(b.backupRoot, filepath.Dir(path))
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return err
	}
	timestamp := time.Now().UnixMicro()
	backupPath := filepath.Join(backupDir, fmt.Sprintf("%s.%d", filepath.Base(path), timestamp))
	return os.WriteFile(backupPath, content, 0644)
}

func (b *Backend) restoreFile(path string) error {
	backupDir := filepath.Join(b.backupRoot, filepath.Dir(path))
	base := filepath.Base(path)
	pattern := fmt.Sprintf("%s.*", base)

	entries, err := filepath.Glob(filepath.Join(backupDir, pattern))
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("no backup file found for %s", path)
	}

	latest := entries[len(entries)-1]
	backupContent, err := os.ReadFile(latest)
	if err != nil {
		return fmt.Errorf("read backup %s: %w", latest, err)
	}

	return atomicWriteFile(path, backupContent, 0644)
}

func (b *Backend) checkConflict(path string, currentContent []byte, expectedChecksum string) error {
	currentHash := sha256.Sum256(currentContent)
	actualChecksum := fmt.Sprintf("%x", currentHash)
	if actualChecksum != expectedChecksum {
		return fmt.Errorf("conflict: %s has been modified externally (expected checksum %s, got %s)", path, expectedChecksum, actualChecksum)
	}
	return nil
}

func (b *Backend) simulateApply(path, content string) {
	log.Info("config write", "path", path, "bytes", len(content), "mode", "simulate")
}

func (b *Backend) simulateRevert(path string) {
	log.Info("config revert", "path", path, "mode", "simulate")
}

func (b *Backend) ReadConfig(path string) (string, error) {
	if !b.simulate && runtime.GOOS == "linux" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", path, err)
		}
		return string(data), nil
	}
	return "(simulated — no real file system access)", nil
}

func parseMode(modeStr string) os.FileMode {
	if modeStr == "" {
		return 0644
	}
	var mode os.FileMode
	if _, err := fmt.Sscanf(modeStr, "%o", &mode); err == nil {
		return mode
	}
	return 0644
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)

	var suffix [16]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return err
	}
	tmp := filepath.Join(dir, fmt.Sprintf(".%s.%x.tmp", filepath.Base(path), suffix))

	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
	if err != nil {
		return err
	}

	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}

	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}

	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}

	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}

	return nil
}

func copyState(s *state.SystemState) *state.SystemState {
	next := state.NewSystemState()
	if s == nil {
		return next
	}
	for k, v := range s.Packages {
		next.Packages[k] = v
	}
	for k, v := range s.Configs {
		next.Configs[k] = v
	}
	for k, v := range s.Services {
		next.Services[k] = v
	}
	next.Boot = s.Boot
	next.Hardware = s.Hardware
	next.CapturedAt = s.CapturedAt
	return next
}
