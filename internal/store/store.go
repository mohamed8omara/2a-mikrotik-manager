// Package store keeps batches, cards, settings and the audit log in one SQLite
// file next to the program.
package store

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Batch struct {
	ID         int64  `json:"id"`
	CreatedAt  string `json:"created_at"`
	PackageID  string `json:"package_id"`
	Qty        int    `json:"qty"`
	PriceEGP   int    `json:"price_egp"`
	IsTrial    bool   `json:"is_trial"`
	Note       string `json:"note"`
	RouterMode string `json:"router_mode"`
	PrintedAt  string `json:"printed_at"`
}

type Card struct {
	ID          int64  `json:"id"`
	BatchID     int64  `json:"batch_id"`
	Serial      int64  `json:"serial"`
	Code        string `json:"code"`
	PackageID   string `json:"package_id"`
	PriceEGP    int    `json:"price_egp"`
	CreatedAt   string `json:"created_at"`
	OnRouter    bool   `json:"on_router"`
	RouterError string `json:"router_error"`
	Disabled    bool   `json:"disabled"`
	PrintedAt   string `json:"printed_at"`
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS batches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			created_at TEXT NOT NULL,
			package_id TEXT NOT NULL,
			qty INTEGER NOT NULL,
			price_egp INTEGER NOT NULL,
			is_trial INTEGER NOT NULL DEFAULT 0,
			note TEXT NOT NULL DEFAULT '',
			router_mode TEXT NOT NULL DEFAULT '',
			printed_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE TABLE IF NOT EXISTS cards (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			batch_id INTEGER NOT NULL,
			serial INTEGER NOT NULL,
			code TEXT NOT NULL UNIQUE,
			package_id TEXT NOT NULL,
			price_egp INTEGER NOT NULL,
			created_at TEXT NOT NULL,
			on_router INTEGER NOT NULL DEFAULT 0,
			router_error TEXT NOT NULL DEFAULT '',
			disabled INTEGER NOT NULL DEFAULT 0,
			printed_at TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_cards_batch ON cards(batch_id)`,
		`CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ts TEXT NOT NULL,
			kind TEXT NOT NULL,
			message TEXT NOT NULL
		)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("تهيئة قاعدة البيانات: %w", err)
		}
	}
	return nil
}

func now() string { return time.Now().Format(time.RFC3339) }

func (s *Store) NextSerial() (int64, error) {
	var max sql.NullInt64
	if err := s.db.QueryRow(`SELECT MAX(serial) FROM cards`).Scan(&max); err != nil {
		return 0, err
	}
	return max.Int64 + 1, nil
}

func (s *Store) CreateBatch(b Batch) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO batches(created_at, package_id, qty, price_egp, is_trial, note, router_mode)
		VALUES(?,?,?,?,?,?,?)`, now(), b.PackageID, b.Qty, b.PriceEGP, b.IsTrial, b.Note, b.RouterMode)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) AddCard(c Card) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO cards(batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error)
		VALUES(?,?,?,?,?,?,?,?)`, c.BatchID, c.Serial, c.Code, c.PackageID, c.PriceEGP, now(), c.OnRouter, c.RouterError)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) CodeExists(code string) (bool, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM cards WHERE code=?`, code).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) UpdateCardRouter(id int64, onRouter bool, errMsg string) error {
	_, err := s.db.Exec(`UPDATE cards SET on_router=?, router_error=? WHERE id=?`, onRouter, errMsg, id)
	return err
}

func (s *Store) SetCardDisabled(code string, disabled bool) error {
	_, err := s.db.Exec(`UPDATE cards SET disabled=? WHERE code=?`, disabled, code)
	return err
}

func (s *Store) DeleteCard(code string) error {
	_, err := s.db.Exec(`DELETE FROM cards WHERE code=?`, code)
	return err
}

func (s *Store) Batch(id int64) (*Batch, error) {
	var b Batch
	err := s.db.QueryRow(`SELECT id, created_at, package_id, qty, price_egp, is_trial, note, router_mode, printed_at
		FROM batches WHERE id=?`, id).
		Scan(&b.ID, &b.CreatedAt, &b.PackageID, &b.Qty, &b.PriceEGP, &b.IsTrial, &b.Note, &b.RouterMode, &b.PrintedAt)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *Store) MarkBatchPrinted(id int64) error {
	_, err := s.db.Exec(`UPDATE batches SET printed_at=? WHERE id=?`, now(), id)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`UPDATE cards SET printed_at=? WHERE batch_id=?`, now(), id)
	return err
}

func (s *Store) Batches(limit int) ([]Batch, error) {
	rows, err := s.db.Query(`SELECT id, created_at, package_id, qty, price_egp, is_trial, note, router_mode, printed_at
		FROM batches ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Batch
	for rows.Next() {
		var b Batch
		if err := rows.Scan(&b.ID, &b.CreatedAt, &b.PackageID, &b.Qty, &b.PriceEGP, &b.IsTrial, &b.Note, &b.RouterMode, &b.PrintedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) CardsByBatch(batchID int64) ([]Card, error) {
	rows, err := s.db.Query(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at
		FROM cards WHERE batch_id=? ORDER BY serial`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Card
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SearchCards finds cards by code or serial.
func (s *Store) SearchCards(q string, limit int) ([]Card, error) {
	like := "%" + q + "%"
	rows, err := s.db.Query(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at
		FROM cards WHERE code LIKE ? OR CAST(serial AS TEXT) LIKE ? ORDER BY id DESC LIMIT ?`, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Card
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Card(code string) (*Card, error) {
	var c Card
	err := s.db.QueryRow(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at
		FROM cards WHERE code=?`, code).
		Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

type Stats struct {
	TotalCards   int   `json:"total_cards"`
	TotalBatches int   `json:"total_batches"`
	RevenueEGP   int64 `json:"revenue_egp"`
	TodayCards   int   `json:"today_cards"`
}

func (s *Store) Stats() (Stats, error) {
	var st Stats
	if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(price_egp),0) FROM cards`).Scan(&st.TotalCards, &st.RevenueEGP); err != nil {
		return st, err
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM batches`).Scan(&st.TotalBatches); err != nil {
		return st, err
	}
	today := time.Now().Format("2006-01-02")
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM cards WHERE created_at LIKE ?`, today+"%").Scan(&st.TodayCards); err != nil {
		return st, err
	}
	return st, nil
}

func (s *Store) SetSetting(k, v string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v)
	return err
}

func (s *Store) Setting(k string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, k).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func (s *Store) Log(kind, message string) {
	s.db.Exec(`INSERT INTO events(ts, kind, message) VALUES(?,?,?)`, now(), kind, message)
}

type Event struct {
	TS      string `json:"ts"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

func (s *Store) Events(limit int) ([]Event, error) {
	rows, err := s.db.Query(`SELECT ts, kind, message FROM events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.TS, &e.Kind, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
