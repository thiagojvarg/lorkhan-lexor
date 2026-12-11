// Package store provides the SQLite persistence layer for Lorkhan Lexor.
// All business data lives in a single local database file managed here.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when the requested record does not exist.
var ErrNotFound = errors.New("registro no encontrado")

// Store wraps the SQLite connection used by the application.
type Store struct {
	mu   sync.RWMutex
	db   *sql.DB
	path string
}

// now returns the current local timestamp in RFC3339 format.
func now() string { return time.Now().Format(time.RFC3339) }

// today returns the current local date as YYYY-MM-DD.
func today() string { return time.Now().Format("2006-01-02") }

// Open opens (creating it when necessary) the database at path and runs the
// migrations. The special path ":memory:" opens a private in-memory database,
// which is used by the tests.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if err := s.reopen(); err != nil {
		return nil, err
	}
	return s, nil
}

// DatabasePath returns the filesystem path backing the store.
func (s *Store) DatabasePath() string { return s.path }

// buildDSN converts a database path into a modernc.org/sqlite DSN with the
// pragmas required by the application.
func buildDSN(path string) string {
	if path == ":memory:" {
		q := url.Values{}
		q.Add("_pragma", "foreign_keys(1)")
		q.Add("_pragma", "busy_timeout(5000)")
		return "file:lorkhanlexor-mem?mode=memory&cache=shared&" + q.Encode()
	}
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(NORMAL)")
	return (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String()
}

// reopen closes the current connection (if any) and opens a fresh one,
// applying migrations afterwards.
func (s *Store) reopen() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reopenLocked()
}

func (s *Store) reopenLocked() error {
	if s.path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
			return fmt.Errorf("no se pudo crear el directorio de datos: %w", err)
		}
	}

	var db *sql.DB
	dsn := buildDSN(s.path)
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		db, err = sql.Open("sqlite", dsn)
		if err != nil {
			return fmt.Errorf("no se pudo abrir la base de datos: %w", err)
		}
		// A small pool gives the autosave write its own connection while the
		// reads from the 5s poll, the statistics and the agent API run on the
		// others; WAL mode plus busy_timeout serialise the writers safely.
		db.SetMaxOpenConns(4)
		db.SetMaxIdleConns(4)
		if pingErr := db.Ping(); pingErr == nil {
			break
		} else {
			err = pingErr
			_ = db.Close()
			// Another process (or a stale lock) may hold the file briefly.
			time.Sleep(150 * time.Millisecond)
		}
	}
	if err != nil {
		return fmt.Errorf("no se pudo abrir la base de datos: %w", err)
	}

	old := s.db
	s.db = db
	if old != nil {
		_ = old.Close()
	}
	if err := s.migrate(db); err != nil {
		_ = db.Close()
		s.db = nil
		return fmt.Errorf("no se pudo preparar la base de datos: %w", err)
	}
	return nil
}

// Close releases the database connection.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

// database returns the current connection guarding against a concurrent
// restore swapping the handle.
func (s *Store) database() *sql.DB {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.db
}

const schemaVersion = 1

// migrations lists the schema versions applied in order.
var migrations = []string{
	// v1 — initial schema.
	`
	CREATE TABLE IF NOT EXISTS schema_version (
		version INTEGER NOT NULL
	);
	CREATE TABLE IF NOT EXISTS novels (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		author TEXT NOT NULL DEFAULT '',
		genre TEXT NOT NULL DEFAULT '',
		synopsis TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'borrador',
		cover BLOB,
		word_count INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS chapters (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		novel_id INTEGER NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
		title TEXT NOT NULL DEFAULT '',
		position INTEGER NOT NULL,
		content TEXT NOT NULL DEFAULT '',
		words INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_chapters_novel ON chapters(novel_id, position);
	CREATE TABLE IF NOT EXISTS entities (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		novel_id INTEGER NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		name TEXT NOT NULL,
		role TEXT NOT NULL DEFAULT '',
		description TEXT NOT NULL DEFAULT '',
		position INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_entities_novel ON entities(novel_id, kind, position);
	CREATE TABLE IF NOT EXISTS reading_progress (
		novel_id INTEGER PRIMARY KEY REFERENCES novels(id) ON DELETE CASCADE,
		chapter_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
		chapter_position INTEGER NOT NULL DEFAULT 0,
		ratio REAL NOT NULL DEFAULT 0,
		completed INTEGER NOT NULL DEFAULT 0,
		updated_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS bookmarks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		novel_id INTEGER NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
		chapter_id INTEGER NOT NULL REFERENCES chapters(id) ON DELETE CASCADE,
		label TEXT NOT NULL DEFAULT '',
		excerpt TEXT NOT NULL DEFAULT '',
		ratio REAL NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_bookmarks_novel ON bookmarks(novel_id, created_at);
	CREATE TABLE IF NOT EXISTS daily_words (
		novel_id INTEGER NOT NULL REFERENCES novels(id) ON DELETE CASCADE,
		day TEXT NOT NULL,
		delta INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (novel_id, day)
	);
	CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	);
	`,
}

// migrate creates or upgrades the schema up to schemaVersion. It receives the
// connection explicitly because reopenLocked already holds the write lock and
// must not go through database(), which would deadlock on the same mutex.
func (s *Store) migrate(db *sql.DB) error {
	if db == nil {
		return errors.New("base de datos no disponible")
	}

	var current int
	err := db.QueryRow(`SELECT version FROM schema_version LIMIT 1`).Scan(&current)
	switch {
	case err == nil:
		// Known version.
	case errors.Is(err, sql.ErrNoRows):
		current = 0
	default:
		// The table does not exist yet.
		current = 0
		if _, createErr := db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`); createErr != nil {
			return createErr
		}
	}

	if current > schemaVersion {
		return fmt.Errorf("la base de datos (versión %d) es más reciente que la aplicación (versión %d); actualiza Lorkhan Lexor", current, schemaVersion)
	}

	for v := current; v < schemaVersion; v++ {
		stmt := migrations[v]
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(stmt); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migración a versión %d falló: %w", v+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_version (version) VALUES (?)`, v+1); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	// When current == 0 the CREATE TABLE IF NOT EXISTS statements above may
	// have created an empty schema_version; ensure exactly one row exists.
	_, _ = db.Exec(`DELETE FROM schema_version WHERE version NOT IN (SELECT MAX(version) FROM schema_version)`)
	return nil
}

// GetSetting returns the raw JSON value stored for key.
func (s *Store) GetSetting(key string) (string, bool, error) {
	db := s.database()
	var value string
	err := db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// SetSetting stores a raw JSON value for key.
func (s *Store) SetSetting(key, value string) error {
	db := s.database()
	_, err := db.Exec(`
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	return err
}

// escapeLike escapes the LIKE wildcards of a user search term.
func escapeLike(term string) string {
	term = strings.ReplaceAll(term, `\`, `\\`)
	term = strings.ReplaceAll(term, `%`, `\%`)
	term = strings.ReplaceAll(term, `_`, `\_`)
	return term
}

// clampRatio keeps a reading ratio inside [0,1] and rejects NaN/Inf.
func clampRatio(ratio float64) (float64, error) {
	if ratio != ratio || ratio > 1e300 || ratio < -1e300 {
		return 0, fmt.Errorf("posición de lectura no válida")
	}
	if ratio < 0 {
		return 0, nil
	}
	if ratio > 1 {
		return 1, nil
	}
	return ratio, nil
}
