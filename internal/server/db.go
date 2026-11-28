package server

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const (
	activeStateSQL = `('PENDING','APPROVED','BORROWED')`

	equipmentColumns = `e.id, e.name, e.model, e.category, e.status,
		e.total_quantity, e.remark, e.created_at, e.updated_at`

	borrowColumns = `br.id, br.equipment_id, br.equipment_name, br.equipment_model,
		br.user_id, br.username, br.quantity, br.start_at, br.end_at,
		br.purpose, br.state, br.reviewer_id, br.reviewer_name, br.review_at,
		br.reject_reason, br.pickup_at, br.return_at, br.created_at, br.updated_at`
)

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id            INTEGER PRIMARY KEY AUTOINCREMENT,
		username      TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		role          TEXT NOT NULL,
		created_at    INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS equipment (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		name           TEXT NOT NULL,
		model          TEXT NOT NULL,
		category       TEXT NOT NULL DEFAULT '',
		status         TEXT NOT NULL,
		total_quantity INTEGER NOT NULL,
		remark         TEXT NOT NULL DEFAULT '',
		created_at     INTEGER NOT NULL,
		updated_at     INTEGER NOT NULL,
		UNIQUE(name, model)
	)`,
	`CREATE TABLE IF NOT EXISTS borrow_requests (
		id              INTEGER PRIMARY KEY AUTOINCREMENT,
		equipment_id    INTEGER NOT NULL REFERENCES equipment(id),
		equipment_name  TEXT NOT NULL,
		equipment_model TEXT NOT NULL,
		user_id         INTEGER NOT NULL REFERENCES users(id),
		username        TEXT NOT NULL,
		quantity        INTEGER NOT NULL,
		start_at        INTEGER NOT NULL,
		end_at          INTEGER NOT NULL,
		purpose         TEXT NOT NULL,
		state           TEXT NOT NULL,
		reviewer_id     INTEGER REFERENCES users(id),
		reviewer_name   TEXT,
		review_at       INTEGER,
		reject_reason   TEXT,
		pickup_at       INTEGER,
		return_at       INTEGER,
		created_at      INTEGER NOT NULL,
		updated_at      INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_borrow_equipment_window
		ON borrow_requests(equipment_id, state, start_at, end_at)`,
	`CREATE INDEX IF NOT EXISTS idx_borrow_user_created
		ON borrow_requests(user_id, created_at DESC, id DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_borrow_created
		ON borrow_requests(created_at DESC, id DESC)`,
	`CREATE TABLE IF NOT EXISTS idempotency_keys (
		user_id      INTEGER NOT NULL REFERENCES users(id),
		key          TEXT NOT NULL,
		request_hash TEXT NOT NULL,
		data_json    TEXT NOT NULL,
		created_at   INTEGER NOT NULL,
		expires_at   INTEGER NOT NULL,
		PRIMARY KEY(user_id, key)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_idempotency_expiry
		ON idempotency_keys(expires_at)`,
}

func openDatabase(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	u := url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}
	q := u.Query()
	q.Set("_foreign_keys", "on")
	q.Set("_busy_timeout", "5000")
	q.Set("_journal_mode", "WAL")
	q.Set("_synchronous", "NORMAL")
	q.Set("_txlock", "immediate")
	u.RawQuery = q.Encode()

	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return nil, fmt.Errorf("open sqlite database: %w", err)
	}
	// A single connection keeps read-modify-write sequences deterministic for
	// this small app and avoids SQLITE_BUSY between the app's own goroutines.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect sqlite database: %w", err)
	}

	for _, stmt := range []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA busy_timeout = 5000`,
		`PRAGMA journal_mode = WAL`,
		`PRAGMA synchronous = NORMAL`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("configure sqlite: %w", err)
		}
	}

	for _, stmt := range schemaStatements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply schema: %w", err)
		}
	}

	_ = os.Chmod(abs, 0o600)
	if err := purgeExpiredIdempotency(ctx, db, time.Now()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("purge expired idempotency keys: %w", err)
	}
	return db, nil
}

func secretPathFor(dbPath string) string {
	return filepath.Join(filepath.Dir(dbPath), ".token-secret")
}

type seedUser struct {
	ID       int64
	Username string
	Password string
	Role     string
}

func (s *Server) seed(now time.Time) error {
	nowNanos := now.UnixNano()
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	users := []seedUser{
		{1, "stu_a", "StuA@12345", roleStudent},
		{2, "stu_b", "StuB@12345", roleStudent},
		{3, "admin", "Admin@12345", roleAdmin},
	}
	for _, u := range users {
		var exists int
		err := tx.QueryRowContext(context.Background(),
			`SELECT COUNT(1) FROM users WHERE username = ?`, u.Username).Scan(&exists)
		if err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		hash, err := hashPassword(u.Password)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(context.Background(), `
			INSERT INTO users (id, username, password_hash, role, created_at)
			VALUES (?, ?, ?, ?, ?)`,
			u.ID, u.Username, hash, u.Role, nowNanos); err != nil {
			return err
		}
	}

	type seedEquipment struct {
		ID       int64
		Name     string
		Model    string
		Category string
		Status   string
		Total    int
		Remark   string
	}
	equipmentSeeds := []seedEquipment{
		{1, "示波器", "DS1102Z-E", "仪器", equipmentAvailable, 1, "A-301 实验台"},
		{2, "万用表", "UT61E", "仪器", equipmentAvailable, 3, "B-204 器材柜"},
		{3, "3D 打印机", "Ender-3", "制造设备", equipmentMaintenance, 1, "创客空间"},
	}
	for _, e := range equipmentSeeds {
		if _, err := tx.ExecContext(context.Background(), `
			INSERT OR IGNORE INTO equipment
				(id, name, model, category, status, total_quantity, remark, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID, e.Name, e.Model, e.Category, e.Status, e.Total, e.Remark, nowNanos, nowNanos); err != nil {
			return err
		}
	}

	return tx.Commit()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEquipment(sc rowScanner) (equipment, error) {
	var e equipment
	err := sc.Scan(
		&e.ID, &e.Name, &e.Model, &e.Category, &e.Status,
		&e.TotalQuantity, &e.Remark, &e.CreatedAt, &e.UpdatedAt,
	)
	return e, err
}

func scanEquipmentWithOccupied(sc rowScanner) (equipment, error) {
	var e equipment
	var occupied int64
	err := sc.Scan(
		&e.ID, &e.Name, &e.Model, &e.Category, &e.Status,
		&e.TotalQuantity, &e.Remark, &e.CreatedAt, &e.UpdatedAt,
		&occupied,
	)
	if err != nil {
		return e, err
	}
	e.AvailableQuantity = e.TotalQuantity - int(occupied)
	if e.AvailableQuantity < 0 {
		e.AvailableQuantity = 0
	}
	return e, nil
}

func scanBorrowRequest(sc rowScanner) (borrowRequest, error) {
	var b borrowRequest
	err := sc.Scan(
		&b.ID, &b.EquipmentID, &b.EquipmentName, &b.EquipmentModel,
		&b.UserID, &b.Username, &b.Quantity, &b.StartAt, &b.EndAt,
		&b.Purpose, &b.State, &b.ReviewerID, &b.ReviewerName, &b.ReviewAt,
		&b.RejectReason, &b.PickupAt, &b.ReturnAt, &b.CreatedAt, &b.UpdatedAt,
	)
	return b, err
}

type rowQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func activeRequestsExist(ctx context.Context, q rowQueryer, equipmentID int64) (bool, error) {
	var exists int
	err := q.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM borrow_requests
			WHERE equipment_id = ? AND state IN `+activeStateSQL+`
		)`, equipmentID).Scan(&exists)
	return exists == 1, err
}

func queryOccupied(ctx context.Context, q rowQueryer, equipmentID, windowStart, windowEnd int64) (int64, error) {
	var occupied int64
	err := q.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(quantity), 0)
		FROM borrow_requests
		WHERE equipment_id = ?
		  AND state IN `+activeStateSQL+`
		  AND start_at < ?
		  AND end_at > ?`,
		equipmentID, windowEnd, windowStart).Scan(&occupied)
	return occupied, err
}

type idempotencyRecord struct {
	RequestHash string
	DataJSON    []byte
}

func loadIdempotency(ctx context.Context, tx *sql.Tx, userID int64, key string, now time.Time) (*idempotencyRecord, error) {
	var rec idempotencyRecord
	var expiresAt int64
	err := tx.QueryRowContext(ctx, `
		SELECT request_hash, data_json, expires_at
		FROM idempotency_keys
		WHERE user_id = ? AND key = ?`, userID, key).
		Scan(&rec.RequestHash, &rec.DataJSON, &expiresAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if expiresAt <= now.UnixNano() {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM idempotency_keys WHERE user_id = ? AND key = ?`, userID, key); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return &rec, nil
}

func saveIdempotency(ctx context.Context, tx *sql.Tx, userID int64, key, requestHash string, dataJSON []byte, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO idempotency_keys
			(user_id, key, request_hash, data_json, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		userID, key, requestHash, string(dataJSON), now.UnixNano(), now.Add(24*time.Hour).UnixNano())
	return err
}

func purgeExpiredIdempotency(ctx context.Context, db *sql.DB, now time.Time) error {
	_, err := db.ExecContext(ctx,
		`DELETE FROM idempotency_keys WHERE expires_at <= ?`, now.UnixNano())
	return err
}
