package transaction

import (
	"database/sql"
	"encoding/json"
	"fmt"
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
		)
	`)
	return err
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

	created := tx.CreatedAt.Format(time.RFC3339)
	var committed *string
	if tx.CommittedAt != nil {
		c := tx.CommittedAt.Format(time.RFC3339)
		committed = &c
	}

	_, err = j.db.Exec(`INSERT OR REPLACE INTO transactions
		(id, status, actions, state_before, state_after, created_at, committed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		tx.ID, string(tx.Status), string(actionsJSON), beforeJSON, afterJSON, created, committed)
	return err
}

func (j *Journal) Get(id string) (*Transaction, error) {
	row := j.db.QueryRow(`SELECT id, status, actions, state_before, state_after, created_at, committed_at
		FROM transactions WHERE id = ?`, id)
	return j.scanTx(row)
}

func (j *Journal) LastCommitted() (*Transaction, error) {
	row := j.db.QueryRow(`SELECT id, status, actions, state_before, state_after, created_at, committed_at
		FROM transactions WHERE status = 'committed' ORDER BY created_at DESC LIMIT 1`)
	var id, status, actionsStr string
	var beforeStr, afterStr, createdStr, committedStr *string
	if err := row.Scan(&id, &status, &actionsStr, &beforeStr, &afterStr, &createdStr, &committedStr); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	tx := &Transaction{ID: id, Status: TxStatus(status)}
	json.Unmarshal([]byte(actionsStr), &tx.Actions)
	if afterStr != nil {
		json.Unmarshal([]byte(*afterStr), &tx.StateAfter)
	}
	return tx, nil
}

func (j *Journal) List() ([]*Transaction, error) {
	rows, err := j.db.Query(`SELECT id, status, actions, state_before, state_after, created_at, committed_at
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

	if err := s.Scan(&id, &status, &actionsStr, &beforeStr, &afterStr, &createdStr, &committedStr); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("transaction %s not found", id)
		}
		return nil, err
	}

	tx := &Transaction{ID: id, Status: TxStatus(status)}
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
