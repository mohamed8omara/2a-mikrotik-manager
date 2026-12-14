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
	ID            int64  `json:"id"`
	BatchID       int64  `json:"batch_id"`
	Serial        int64  `json:"serial"`
	Code          string `json:"code"`
	PackageID     string `json:"package_id"`
	PriceEGP      int    `json:"price_egp"`
	CreatedAt     string `json:"created_at"`
	OnRouter      bool   `json:"on_router"`
	RouterError   string `json:"router_error"`
	Disabled      bool   `json:"disabled"`
	PrintedAt     string `json:"printed_at"`
	ExtraBytes    int64  `json:"extra_bytes"`
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`
	// OpenedAt is when the card first showed usage on the router (the sale).
	OpenedAt string `json:"opened_at"`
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
	// columns added after the first version
	extra := []struct{ name, typ string }{
		{"extra_bytes", "INTEGER NOT NULL DEFAULT 0"},
		{"customer_name", "TEXT NOT NULL DEFAULT ''"},
		{"customer_phone", "TEXT NOT NULL DEFAULT ''"},
		{"opened_at", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, c := range extra {
		if err := s.addColumn("cards", c.name, c.typ); err != nil {
			return err
		}
	}
	return nil
}

// addColumn adds a column if the table does not have it yet.
func (s *Store) addColumn(table, name, typ string) error {
	rows, err := s.db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var cid, notnull, pk int
		var cname, ctype string
		var dflt any
		if err := rows.Scan(&cid, &cname, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if cname == name {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = s.db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + name + ` ` + typ)
	return err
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

// AllCards returns every card, newest first, for the live dashboard.
func (s *Store) AllCards(limit int) ([]Card, error) {
	rows, err := s.db.Query(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at, extra_bytes, customer_name, customer_phone, opened_at
		FROM cards ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Card, 0)
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt, &c.ExtraBytes, &c.CustomerName, &c.CustomerPhone, &c.OpenedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddCardExtraBytes records an extension made on the router.
func (s *Store) AddCardExtraBytes(code string, extra int64) error {
	_, err := s.db.Exec(`UPDATE cards SET extra_bytes = extra_bytes + ? WHERE code=?`, extra, code)
	return err
}

// SetCardCustomer stores who bought a card.
func (s *Store) SetCardCustomer(code, name, phone string) error {
	_, err := s.db.Exec(`UPDATE cards SET customer_name=?, customer_phone=? WHERE code=?`, name, phone, code)
	return err
}

// CardsSince returns cards created at or after the given RFC3339 timestamp.
func (s *Store) CardsSince(since string) ([]Card, error) {
	rows, err := s.db.Query(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at, extra_bytes, customer_name, customer_phone, opened_at
		FROM cards WHERE created_at >= ? ORDER BY id DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Card, 0)
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt, &c.ExtraBytes, &c.CustomerName, &c.CustomerPhone, &c.OpenedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetCardOpened records the moment a card first showed usage (the sale).
func (s *Store) SetCardOpened(code, ts string) error {
	_, err := s.db.Exec(`UPDATE cards SET opened_at=? WHERE code=? AND opened_at=''`, ts, code)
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
	out := make([]Batch, 0)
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
	rows, err := s.db.Query(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at, extra_bytes, customer_name, customer_phone, opened_at
		FROM cards WHERE batch_id=? ORDER BY serial`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Card, 0)
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt, &c.ExtraBytes, &c.CustomerName, &c.CustomerPhone, &c.OpenedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SearchCards finds cards by code or serial.
func (s *Store) SearchCards(q string, limit int) ([]Card, error) {
	like := "%" + q + "%"
	rows, err := s.db.Query(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at, extra_bytes, customer_name, customer_phone, opened_at
		FROM cards WHERE code LIKE ? OR CAST(serial AS TEXT) LIKE ? OR customer_name LIKE ? ORDER BY id DESC LIMIT ?`, like, like, like, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Card, 0)
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt, &c.ExtraBytes, &c.CustomerName, &c.CustomerPhone, &c.OpenedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Card(code string) (*Card, error) {
	var c Card
	err := s.db.QueryRow(`SELECT id, batch_id, serial, code, package_id, price_egp, created_at, on_router, router_error, disabled, printed_at, extra_bytes, customer_name, customer_phone, opened_at
		FROM cards WHERE code=?`, code).
		Scan(&c.ID, &c.BatchID, &c.Serial, &c.Code, &c.PackageID, &c.PriceEGP, &c.CreatedAt, &c.OnRouter, &c.RouterError, &c.Disabled, &c.PrintedAt, &c.ExtraBytes, &c.CustomerName, &c.CustomerPhone, &c.OpenedAt)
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
	out := make([]Event, 0)
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.TS, &e.Kind, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
