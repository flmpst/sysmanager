package transaction

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Journal struct {
	db *sql.DB
}

func NewJournal(path string) (*Journal, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open journal db: %w", err)
	}
	db.SetMaxOpenConns(1)
	j := &Journal{db: db}
	if err := j.migrate(); err != nil {
		return nil, fmt.Errorf("journal migrate: %w", err)
	}
	return j, nil
}

// PurgeBefore deletes transactions created before cutoff, except those
// whose status is in keep (failed transactions are evidence — keep them by
// default). Associated events are removed as well. Returns rows deleted.
func (j *Journal) PurgeBefore(cutoff time.Time, keep ...TxStatus) (int64, error) {
	if len(keep) == 0 {
		keep = []TxStatus{StatusFailed}
	}
	placeholders := ""
	args := []any{cutoff.Format(time.RFC3339Nano)}
	for i, st := range keep {
		if i > 0 {
			placeholders += ","
		}
		placeholders += "?"
		args = append(args, string(st))
	}
	txq := `DELETE FROM transactions WHERE created_at < ? AND status NOT IN (` + placeholders + `)`
	res, err := j.db.Exec(txq, args...)
	if err != nil {
		return 0, fmt.Errorf("purge transactions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	// events of purged transactions
	_, err = j.db.Exec(`DELETE FROM events WHERE tx_id NOT IN (SELECT id FROM transactions)`)
	if err != nil {
		return n, fmt.Errorf("purge orphan events: %w", err)
	}
	return n, nil
}

func (j *Journal) Close() error {
	return j.db.Close()
}

type Event struct {
	ID        int64  `json:"id"`
	TxID      string `json:"tx_id"`
	Type      string `json:"event_type"`
	Payload   string `json:"payload,omitempty"`
	CreatedAt string `json:"created_at"`
}

func (j *Journal) migrate() error {
	_, err := j.db.Exec(`
		CREATE TABLE IF NOT EXISTS transactions (
			id TEXT PRIMARY KEY,
			status TEXT NOT NULL,
			actions TEXT NOT NULL DEFAULT '[]',
			state_before TEXT,
			state_after TEXT,
			created_at TEXT NOT NULL,
			committed_at TEXT
		);
		CREATE TABLE IF NOT EXISTS events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			tx_id TEXT NOT NULL,
			event_type TEXT NOT NULL,
			payload TEXT,
			created_at TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL DEFAULT ''
		)
	`)
	if err != nil {
		return err
	}
	// schema migrations (append-only)
	for _, m := range []string{
		`ALTER TABLE transactions ADD COLUMN reason TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE transactions ADD COLUMN state_version INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := j.db.Exec(m); err != nil {
			if !strings.Contains(err.Error(), "duplicate column") {
				return fmt.Errorf("migrate %q: %w", m, err)
			}
		}
	}
	return nil
}

// StateVersion returns the current global state version. It is bumped on
// every successful Commit and Rollback.
func (j *Journal) StateVersion() (uint64, error) {
	var v uint64
	err := j.db.QueryRow(`SELECT COALESCE(CAST(value AS INTEGER), 0) FROM meta WHERE key = 'state_version'`).Scan(&v)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return v, err
}

// bumpStateVersion increments the global state version and returns the new value.
func (j *Journal) bumpStateVersion() (uint64, error) {
	v, err := j.StateVersion()
	if err != nil {
		return 0, err
	}
	v++
	_, err = j.db.Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES ('state_version', ?)`, fmt.Sprintf("%d", v))
	return v, err
}

func (j *Journal) LogEvent(txID, eventType, payload string) error {
	_, err := j.db.Exec(`INSERT INTO events (tx_id, event_type, payload, created_at) VALUES (?, ?, ?, ?)`,
		txID, eventType, payload, time.Now().Format(time.RFC3339))
	return err
}

func (j *Journal) Events(txID string) ([]Event, error) {
	rows, err := j.db.Query(`SELECT id, tx_id, event_type, payload, created_at FROM events WHERE tx_id = ? ORDER BY id`, txID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvents(rows)
}

func (j *Journal) AllEvents() ([]Event, error) {
	rows, err := j.db.Query(`SELECT id, tx_id, event_type, payload, created_at FROM events ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanEvents(rows)
}

func scanEvents(rows *sql.Rows) ([]Event, error) {
	var events []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.TxID, &e.Type, &e.Payload, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (j *Journal) Save(tx *Transaction) error {
	actionsJSON, err := json.Marshal(tx.Actions)
	if err != nil {
		return err
	}
	var beforeJSON, afterJSON *string
	if tx.StateBefore != nil {
		b, _ := json.Marshal(tx.StateBefore)
		s := string(b)
		beforeJSON = &s
	}
	if tx.StateAfter != nil {
		b, _ := json.Marshal(tx.StateAfter)
		s := string(b)
		afterJSON = &s
	}

	created := tx.CreatedAt.Format(time.RFC3339Nano)
	var committed *string
	if tx.CommittedAt != nil {
		c := tx.CommittedAt.Format(time.RFC3339Nano)
		committed = &c
	}

	_, err = j.db.Exec(`INSERT OR REPLACE INTO transactions
		(id, status, actions, state_before, state_after, created_at, committed_at, reason, state_version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		tx.ID, string(tx.Status), string(actionsJSON), beforeJSON, afterJSON, created, committed, tx.Reason, tx.StateVersion)
	return err
}

func (j *Journal) Get(id string) (*Transaction, error) {
	row := j.db.QueryRow(`SELECT id, status, actions, state_before, state_after, created_at, committed_at, reason, state_version
		FROM transactions WHERE id = ?`, id)
	return j.scanTx(row)
}

func (j *Journal) LastCommitted() (*Transaction, error) {
	row := j.db.QueryRow(`SELECT id, status, actions, state_before, state_after, created_at, committed_at, reason, state_version
		FROM transactions WHERE status = 'committed' ORDER BY created_at DESC LIMIT 1`)
	var id, status, actionsStr string
	var beforeStr, afterStr, createdStr, committedStr *string
	var reason string
	var stateVersion uint64
	if err := row.Scan(&id, &status, &actionsStr, &beforeStr, &afterStr, &createdStr, &committedStr, &reason, &stateVersion); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	tx := &Transaction{ID: id, Status: TxStatus(status), Reason: reason, StateVersion: stateVersion}
	json.Unmarshal([]byte(actionsStr), &tx.Actions)
	if afterStr != nil {
		json.Unmarshal([]byte(*afterStr), &tx.StateAfter)
	}
	return tx, nil
}

func (j *Journal) List() ([]*Transaction, error) {
	rows, err := j.db.Query(`SELECT id, status, actions, state_before, state_after, created_at, committed_at, reason, state_version
		FROM transactions ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var txs []*Transaction
	for rows.Next() {
		tx, err := j.scanTx(rows)
		if err != nil {
			return nil, err
		}
		txs = append(txs, tx)
	}
	return txs, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func (j *Journal) scanTx(s scanner) (*Transaction, error) {
	var id, status, actionsStr string
	var beforeStr, afterStr, createdStr, committedStr *string
	var reason string
	var stateVersion uint64

	if err := s.Scan(&id, &status, &actionsStr, &beforeStr, &afterStr, &createdStr, &committedStr, &reason, &stateVersion); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("transaction %s not found", id)
		}
		return nil, err
	}

	tx := &Transaction{ID: id, Status: TxStatus(status), Reason: reason, StateVersion: stateVersion}
	if err := json.Unmarshal([]byte(actionsStr), &tx.Actions); err != nil {
		return nil, err
	}
	if beforeStr != nil {
		json.Unmarshal([]byte(*beforeStr), &tx.StateBefore)
	}
	if afterStr != nil {
		json.Unmarshal([]byte(*afterStr), &tx.StateAfter)
	}
	if createdStr != nil {
		tx.CreatedAt, _ = time.Parse(time.RFC3339, *createdStr)
	}
	if committedStr != nil {
		t, _ := time.Parse(time.RFC3339, *committedStr)
		tx.CommittedAt = &t
	}
	return tx, nil
}
