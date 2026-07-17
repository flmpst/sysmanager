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
		)
	`)
	if err != nil {
		return err
	}
	// schema migration (append-only): reason column
	if _, err := j.db.Exec(`ALTER TABLE transactions ADD COLUMN reason TEXT NOT NULL DEFAULT ''`); err != nil {
		if !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("migrate reason column: %w", err)
		}
	}
	return nil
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
		(id, status, actions, state_before, state_after, created_at, committed_at, reason)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		tx.ID, string(tx.Status), string(actionsJSON), beforeJSON, afterJSON, created, committed, tx.Reason)
	return err
}

func (j *Journal) Get(id string) (*Transaction, error) {
	row := j.db.QueryRow(`SELECT id, status, actions, state_before, state_after, created_at, committed_at, reason
		FROM transactions WHERE id = ?`, id)
	return j.scanTx(row)
}

func (j *Journal) LastCommitted() (*Transaction, error) {
	row := j.db.QueryRow(`SELECT id, status, actions, state_before, state_after, created_at, committed_at, reason
		FROM transactions WHERE status = 'committed' ORDER BY created_at DESC LIMIT 1`)
	var id, status, actionsStr string
	var beforeStr, afterStr, createdStr, committedStr *string
	var reason string
	if err := row.Scan(&id, &status, &actionsStr, &beforeStr, &afterStr, &createdStr, &committedStr, &reason); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	tx := &Transaction{ID: id, Status: TxStatus(status), Reason: reason}
	json.Unmarshal([]byte(actionsStr), &tx.Actions)
	if afterStr != nil {
		json.Unmarshal([]byte(*afterStr), &tx.StateAfter)
	}
	return tx, nil
}

func (j *Journal) List() ([]*Transaction, error) {
	rows, err := j.db.Query(`SELECT id, status, actions, state_before, state_after, created_at, committed_at, reason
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

	if err := s.Scan(&id, &status, &actionsStr, &beforeStr, &afterStr, &createdStr, &committedStr, &reason); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("transaction %s not found", id)
		}
		return nil, err
	}

	tx := &Transaction{ID: id, Status: TxStatus(status), Reason: reason}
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
