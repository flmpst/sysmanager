package transaction

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
)

type ActionType string

const (
	ActionInstall        ActionType = "install"
	ActionRemove         ActionType = "remove"
	ActionUpgrade        ActionType = "upgrade"
	ActionEnable         ActionType = "enable"
	ActionDisable        ActionType = "disable"
	ActionStart          ActionType = "start"
	ActionStop           ActionType = "stop"
	ActionMask           ActionType = "mask"
	ActionUnmask         ActionType = "unmask"
	ActionModifyConfig   ActionType = "modify_config"
	ActionCreateService  ActionType = "create_service"
	ActionSemanticConfig ActionType = "semantic_config"
)

type Action struct {
	Type   ActionType        `json:"type"`
	Target string            `json:"target"`
	Params map[string]string `json:"params,omitempty"`
}

type TxStatus string

const (
	StatusPending    TxStatus = "pending"
	StatusCommitted     TxStatus = "committed"
	StatusStagedOffline TxStatus = "staged_offline"
	StatusRolledBack TxStatus = "rolled_back"
	StatusCancelled  TxStatus = "cancelled"
	StatusFailed     TxStatus = "failed"
)

type Transaction struct {
	ID           string             `json:"id"`
	Actions      []Action           `json:"actions"`
	StateBefore  *state.SystemState `json:"state_before"`
	StateAfter   *state.SystemState `json:"state_after"`
	Status       TxStatus           `json:"status"`
	Reason       string             `json:"reason,omitempty"`
	StateVersion uint64             `json:"state_version"`
	CreatedAt    time.Time          `json:"created_at"`
	CommittedAt  *time.Time         `json:"committed_at,omitempty"`
}

// ErrStateChanged is returned by Commit when the system state was modified
// by another commit after this transaction was created. The caller should
// discard the transaction, re-preview, and create a fresh one.
var ErrStateChanged = errors.New("state changed since transaction was created")

// StateRefresher is optionally implemented by backends whose authoritative state
// lives outside sysmanager's journal (e.g. FMPM v2 fmpm.db). Begin() invokes it
// so CLI operations performed directly via `fmpm` never cause state split-brain.
type StateRefresher interface {
	RefreshState(current *state.SystemState) error
}

// OfflineStageDetector is optionally implemented by backends that may stage
// critical_runtime updates for @sre offline application instead of applying online.
type OfflineStageDetector interface {
	ConsumeStagedOffline() bool
}

type Manager struct {
	backends []Backend
	journal  *Journal
	txIndex  uint64
	mu       sync.Mutex // serializes Commit and Rollback (state mutations)
}

func NewManager(j *Journal) *Manager {
	return &Manager{
		journal: j,
		txIndex: 0,
	}
}

func (m *Manager) RegisterBackend(b Backend) {
	m.backends = append(m.backends, b)
}

func (m *Manager) Begin() (*Transaction, error) {
	m.txIndex++
	id := fmt.Sprintf("tx-%d-%d", time.Now().UnixMilli(), m.txIndex)

	last, _ := m.journal.LastCommitted()
	current := state.NewSystemState()
	if last != nil && last.StateAfter != nil {
		current = last.StateAfter
	}
	for _, b := range m.backends {
		if r, ok := b.(StateRefresher); ok {
			_ = r.RefreshState(current)
		}
	}
	version, err := m.journal.StateVersion()
	if err != nil {
		return nil, fmt.Errorf("state version: %w", err)
	}

	tx := &Transaction{
		ID:           id,
		Status:       StatusPending,
		StateBefore:  current,
		StateVersion: version,
		CreatedAt:    time.Now(),
	}
	if err := m.journal.Save(tx); err != nil {
		return nil, fmt.Errorf("journal save: %w", err)
	}
	return tx, nil
}

func (m *Manager) AddAction(tx *Transaction, act Action) error {
	if tx.Status != StatusPending {
		return errors.New("transaction is not pending")
	}
	h, err := newHandler(m.backends, act)
	if err != nil {
		return err
	}
	if err := h.Validate(tx.StateBefore); err != nil {
		return fmt.Errorf("%s validation failed: %w", h.Type(), err)
	}
	tx.Actions = append(tx.Actions, act)
	return m.journal.Save(tx)
}

func (m *Manager) Preview(tx *Transaction) (*state.Diff, error) {
	if tx.Status != StatusPending {
		return nil, errors.New("transaction is not pending")
	}
	current := tx.StateBefore
	for _, act := range tx.Actions {
		h, err := newHandler(m.backends, act)
		if err != nil {
			return nil, err
		}
		next, err := h.Plan(current)
		if err != nil {
			return nil, fmt.Errorf("%s plan failed: %w", h.Type(), err)
		}
		current = next
	}
	current.CapturedAt = time.Now()
	return tx.StateBefore.Diff(current), nil
}

// Commit applies all actions. Commits are serialized via a global lock;
// optimistic concurrency: if the system state version changed since the
// transaction was created, Commit fails with ErrStateChanged so the caller
// can re-preview against the new state.
func (m *Manager) Commit(tx *Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if tx.Status != StatusPending {
		return errors.New("transaction is not pending")
	}

	current, err := m.journal.StateVersion()
	if err != nil {
		return fmt.Errorf("state version: %w", err)
	}
	if current != tx.StateVersion {
		tx.Status = StatusFailed
		m.journal.Save(tx)
		return fmt.Errorf("%w (version %d -> %d): discard this transaction, re-preview, and create a new one",
			ErrStateChanged, tx.StateVersion, current)
	}

	currentState := tx.StateBefore
	for _, act := range tx.Actions {
		h, err := newHandler(m.backends, act)
		if err != nil {
			tx.Status = StatusFailed
			m.journal.Save(tx)
			return fmt.Errorf("commit failed: %w", err)
		}
		next, err := h.Apply(currentState)
		if err != nil {
			tx.Status = StatusFailed
			m.journal.Save(tx)
			return fmt.Errorf("%s apply failed: %w", h.Type(), err)
		}
		currentState = next
	}

	now := time.Now()
	currentState.CapturedAt = now
	stagedOffline := false
	for _, b := range m.backends {
		if d, ok := b.(OfflineStageDetector); ok && d.ConsumeStagedOffline() {
			stagedOffline = true
		}
	}
	tx.StateAfter = currentState
	if stagedOffline {
		tx.Status = StatusStagedOffline
	} else {
		tx.Status = StatusCommitted
	}
	tx.CommittedAt = &now
	if _, err := m.journal.bumpStateVersion(); err != nil {
		return fmt.Errorf("bump state version: %w", err)
	}
	return m.journal.Save(tx)
}

func (m *Manager) Rollback(tx *Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if tx.Status != StatusCommitted {
		return errors.New("transaction is not committed")
	}

	// refuse early if any action is outside the rollback boundary
	for _, act := range tx.Actions {
		h, err := newHandler(m.backends, act)
		if err != nil {
			return fmt.Errorf("rollback failed: %w", err)
		}
		if !h.Rollbackable() {
			return fmt.Errorf("action %s:%s is not rollbackable", act.Type, act.Target)
		}
	}

	current := tx.StateAfter
	if current == nil {
		current = tx.StateBefore
	}
	for i := len(tx.Actions) - 1; i >= 0; i-- {
		act := tx.Actions[i]
		h, err := newHandler(m.backends, act)
		if err != nil {
			return fmt.Errorf("rollback failed: %w", err)
		}
		next, err := h.Revert(current)
		if err != nil {
			return fmt.Errorf("rollback failed on %s:%s: %w", h.Type(), h.Target(), err)
		}
		current = next
	}

	tx.StateAfter = current
	tx.Status = StatusRolledBack
	if _, err := m.journal.bumpStateVersion(); err != nil {
		return fmt.Errorf("bump state version: %w", err)
	}
	return m.journal.Save(tx)
}

func (m *Manager) Cancel(tx *Transaction) error {
	if tx.Status != StatusPending {
		return errors.New("transaction is not pending")
	}
	tx.Status = StatusCancelled
	now := time.Now()
	tx.CommittedAt = &now
	return m.journal.Save(tx)
}

// SetReason attaches a human-readable reason to a pending transaction
// (e.g. "user clicked Install firefox" or "sysman install --reason ...").
func (m *Manager) SetReason(tx *Transaction, reason string) error {
	if tx.Status != StatusPending {
		return errors.New("transaction is not pending")
	}
	tx.Reason = reason
	return m.journal.Save(tx)
}

func (m *Manager) LastState() *state.SystemState {
	last, _ := m.journal.LastCommitted()
	if last != nil && last.StateAfter != nil {
		return last.StateAfter
	}
	return state.NewSystemState()
}

func (m *Manager) Get(id string) (*Transaction, error) {
	return m.journal.Get(id)
}

func (m *Manager) History() ([]*Transaction, error) {
	return m.journal.List()
}

// PurgeBefore removes history older than the given age, keeping failed
// transactions. Returns the number of transactions deleted.
func (m *Manager) PurgeBefore(olderThan time.Duration) (int64, error) {
	return m.journal.PurgeBefore(time.Now().Add(-olderThan))
}
