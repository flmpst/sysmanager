package transaction

import (
	"errors"
	"fmt"
	"time"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
)

type ActionType string

const (
	ActionInstall      ActionType = "install"
	ActionRemove       ActionType = "remove"
	ActionEnable       ActionType = "enable"
	ActionDisable      ActionType = "disable"
	ActionStart        ActionType = "start"
	ActionStop         ActionType = "stop"
	ActionMask         ActionType = "mask"
	ActionUnmask       ActionType = "unmask"
	ActionModifyConfig ActionType = "modify_config"
)

type Action struct {
	Type   ActionType        `json:"type"`
	Target string            `json:"target"`
	Params map[string]string `json:"params,omitempty"`
}

type TxStatus string

const (
	StatusPending    TxStatus = "pending"
	StatusCommitted  TxStatus = "committed"
	StatusRolledBack TxStatus = "rolled_back"
	StatusCancelled  TxStatus = "cancelled"
	StatusFailed     TxStatus = "failed"
)

type Transaction struct {
	ID          string           `json:"id"`
	Actions     []Action         `json:"actions"`
	StateBefore *state.SystemState `json:"state_before"`
	StateAfter  *state.SystemState `json:"state_after"`
	Status      TxStatus         `json:"status"`
	CreatedAt   time.Time        `json:"created_at"`
	CommittedAt *time.Time       `json:"committed_at,omitempty"`
}

type Manager struct {
	backends []Backend
	journal  *Journal
	txIndex  uint64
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

	tx := &Transaction{
		ID:          id,
		Status:      StatusPending,
		StateBefore: current,
		CreatedAt:   time.Now(),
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
	b, ok := handlerFor(m.backends, act)
	if !ok {
		return fmt.Errorf("no backend can handle action %s:%s", act.Type, act.Target)
	}
	if err := b.Validate(act, tx.StateBefore); err != nil {
		return fmt.Errorf("backend %s validation failed: %w", b.Name(), err)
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
		b, ok := handlerFor(m.backends, act)
		if !ok {
			return nil, fmt.Errorf("no backend could handle action %s:%s", act.Type, act.Target)
		}
		next, err := b.Plan(current, act)
		if err != nil {
			return nil, fmt.Errorf("%s plan failed: %w", b.Name(), err)
		}
		current = next
	}
	current.CapturedAt = time.Now()
	return tx.StateBefore.Diff(current), nil
}

func (m *Manager) Commit(tx *Transaction) error {
	if tx.Status != StatusPending {
		return errors.New("transaction is not pending")
	}

	current := tx.StateBefore
	for _, act := range tx.Actions {
		b, ok := handlerFor(m.backends, act)
		if !ok {
			tx.Status = StatusFailed
			m.journal.Save(tx)
			return fmt.Errorf("no backend could handle action %s:%s", act.Type, act.Target)
		}
		next, err := b.Apply(current, act)
		if err != nil {
			tx.Status = StatusFailed
			m.journal.Save(tx)
			return fmt.Errorf("%s apply failed: %w", b.Name(), err)
		}
		current = next
	}

	now := time.Now()
	current.CapturedAt = now
	tx.StateAfter = current
	tx.Status = StatusCommitted
	tx.CommittedAt = &now
	return m.journal.Save(tx)
}

func (m *Manager) Rollback(tx *Transaction) error {
	if tx.Status != StatusCommitted {
		return errors.New("transaction is not committed")
	}

	current := tx.StateAfter
	if current == nil {
		current = tx.StateBefore
	}
	for i := len(tx.Actions) - 1; i >= 0; i-- {
		act := tx.Actions[i]
		b, ok := handlerFor(m.backends, act)
		if !ok {
			return fmt.Errorf("rollback failed on action %s:%s", act.Type, act.Target)
		}
		next, err := b.Revert(current, act)
		if err != nil {
			return fmt.Errorf("rollback failed on action %s:%s: %w", act.Type, act.Target, err)
		}
		current = next
	}

	tx.StateAfter = current
	tx.Status = StatusRolledBack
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
