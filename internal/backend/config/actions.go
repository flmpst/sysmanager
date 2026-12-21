package config

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

type modifyConfigAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *modifyConfigAction) Description() string {
	op := a.Params["operation"]
	if op == "" {
		op = "replace"
	}
	return fmt.Sprintf("modify %s (%s)", a.Target(), op)
}

func (a *modifyConfigAction) Validate(current *state.SystemState) error {
	if a.Target() == "" {
		return fmt.Errorf("config: target path is empty")
	}
	if !filepath.IsAbs(a.Target()) {
		return fmt.Errorf("config: target must be an absolute path, got %s", a.Target())
	}
	if a.Params["operation"] == "delete" {
		return nil
	}
	if a.Params == nil || a.Params["content"] == "" {
		return fmt.Errorf("config: content parameter is required")
	}
	return nil
}

func (a *modifyConfigAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	path := a.Target()
	if a.Params["operation"] == "delete" {
		next := copyState(current)
		delete(next.Configs, path)
		return next, nil
	}
	paramContent := a.Params["content"]
	mode := parseMode(a.Params["mode"])
	operation := a.Params["operation"]
	if operation == "" {
		operation = "replace"
	}

	var currentContent []byte
	if existing, ok := current.Configs[path]; ok {
		currentContent = existing.Content
	}

	finalContent, err := computeContent(currentContent, []byte(paramContent), operation)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}

	hash := sha256.Sum256(finalContent)
	next := copyState(current)
	if next.Configs == nil {
		next.Configs = make(map[string]state.ConfigFileState)
	}
	next.Configs[path] = state.ConfigFileState{
		Path:     path,
		Content:  finalContent,
		Checksum: fmt.Sprintf("%x", hash),
		Mode:     mode,
	}
	return next, nil
}

func (a *modifyConfigAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	path := a.Target()
	if a.Params["operation"] == "delete" {
		return a.applyDelete(current)
	}
	paramContent := a.Params["content"]
	mode := parseMode(a.Params["mode"])
	operation := a.Params["operation"]
	if operation == "" {
		operation = "replace"
	}
	expectedChecksum := a.Params["expected_checksum"]

	var currentContent []byte
	currentExists := false

	if !a.b.simulate && runtime.GOOS == "linux" {
		var err error
		currentContent, err = os.ReadFile(path)
		currentExists = err == nil
	} else {
		if existing, ok := current.Configs[path]; ok {
			currentContent = existing.Content
			currentExists = true
		}
	}

	if expectedChecksum != "" && currentExists {
		if err := a.b.checkConflict(path, currentContent, expectedChecksum); err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
	}

	finalContent, err := computeContent(currentContent, []byte(paramContent), operation)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}

	if !a.b.simulate && runtime.GOOS == "linux" {
		var backupContent []byte
		if currentExists {
			backupContent = currentContent
		}
		a.b.storeBackup(path, backupContent)
		if currentExists {
			if err := a.b.backupFile(path, currentContent); err != nil {
				return nil, fmt.Errorf("config: backup failed: %w", err)
			}
		}
		if err := atomicWriteFile(path, finalContent, mode); err != nil {
			return nil, fmt.Errorf("config: write %s: %w", path, err)
		}
		log.Info("config written", "path", path, "operation", operation, "bytes", len(finalContent), "hash", fmt.Sprintf("%x", sha256.Sum256(finalContent)))
	} else {
		var backupContent []byte
		if currentExists {
			backupContent = currentContent
		}
		a.b.storeBackup(path, backupContent)
		a.b.simulateApply(path, string(finalContent))
	}

	hash := sha256.Sum256(finalContent)
	next := copyState(current)
	if next.Configs == nil {
		next.Configs = make(map[string]state.ConfigFileState)
	}
	next.Configs[path] = state.ConfigFileState{
		Path:     path,
		Content:  finalContent,
		Checksum: fmt.Sprintf("%x", hash),
		Mode:     mode,
	}
	return next, nil
}

// applyDelete removes a config file with backup so the transaction can be
// rolled back. Deleting a nonexistent file is a no-op (idempotent).
func (a *modifyConfigAction) applyDelete(current *state.SystemState) (*state.SystemState, error) {
	path := a.Target()
	if !a.b.simulate && runtime.GOOS == "linux" {
		content, err := os.ReadFile(path)
		if err == nil {
			a.b.storeBackup(path, content)
			if err := a.b.backupFile(path, content); err != nil {
				return nil, fmt.Errorf("config: backup failed: %w", err)
			}
			if err := os.Remove(path); err != nil {
				return nil, fmt.Errorf("config: delete %s: %w", path, err)
			}
			log.Info("config deleted", "path", path)
		} else if !os.IsNotExist(err) {
			return nil, fmt.Errorf("config: read %s: %w", path, err)
		}
	} else {
		a.b.simulateApply(path, "(delete)")
	}
	next := copyState(current)
	delete(next.Configs, path)
	return next, nil
}

func (a *modifyConfigAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	path := a.Target()

	backupContent, err := a.b.readBackup(path)
	if err != nil {
		return nil, fmt.Errorf("config revert: %w", err)
	}

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.restoreFile(path); err != nil {
			return nil, fmt.Errorf("config revert: %w", err)
		}
	} else {
		a.b.simulateRevert(path)
	}

	hash := sha256.Sum256(backupContent)
	var mode os.FileMode = 0644
	if existing, ok := current.Configs[path]; ok {
		mode = existing.Mode
	}

	next := copyState(current)
	if next.Configs == nil {
		next.Configs = make(map[string]state.ConfigFileState)
	}
	next.Configs[path] = state.ConfigFileState{
		Path:     path,
		Content:  backupContent,
		Checksum: fmt.Sprintf("%x", hash),
		Mode:     mode,
	}
	return next, nil
}
