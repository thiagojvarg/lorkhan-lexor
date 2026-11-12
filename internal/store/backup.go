package store

import (
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"lorkhanlexor/internal/models"
)

const backupPrefix = "lorkhan-lexor-"

// CreateBackup writes a consistent snapshot of the database into dir using
// SQLite's VACUUM INTO, which is safe while the application is running.
func (s *Store) CreateBackup(dir string) (models.BackupInfo, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return models.BackupInfo{}, fmt.Errorf("no se pudo crear la carpeta de copias: %w", err)
	}

	name := backupPrefix + time.Now().Format("20060102-150405") + ".db"
	dst := filepath.Join(dir, name)
	for i := 1; ; i++ {
		if _, err := os.Stat(dst); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("%s%s-%d.db", backupPrefix, time.Now().Format("20060102-150405"), i)
		dst = filepath.Join(dir, name)
	}

	db := s.database()
	// VACUUM INTO accepts an SQL expression; escape quotes in the path.
	quoted := strings.ReplaceAll(dst, "'", "''")
	if _, err := db.Exec(`VACUUM INTO '` + quoted + `'`); err != nil {
		return models.BackupInfo{}, fmt.Errorf("no se pudo crear la copia de seguridad: %w", err)
	}
	return backupInfoFor(dst)
}

// ListBackups returns the backup files stored in dir, most recent first.
func (s *Store) ListBackups(dir string) ([]models.BackupInfo, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return []models.BackupInfo{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer la carpeta de copias: %w", err)
	}

	var result []models.BackupInfo
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), backupPrefix) || !strings.HasSuffix(entry.Name(), ".db") {
			continue
		}
		info, err := backupInfoFor(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		result = append(result, info)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].CreatedAt == result[j].CreatedAt {
			return result[i].Name > result[j].Name
		}
		return result[i].CreatedAt > result[j].CreatedAt
	})
	return result, nil
}

func backupInfoFor(path string) (models.BackupInfo, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return models.BackupInfo{}, err
	}
	return models.BackupInfo{
		Name:      filepath.Base(path),
		SizeBytes: stat.Size(),
		CreatedAt: stat.ModTime().Format(time.RFC3339),
	}, nil
}

// DeleteBackup removes a single backup file. The name must be a plain file
// name inside the backup directory.
func (s *Store) DeleteBackup(dir, name string) error {
	path, err := safeBackupPath(dir, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("no se pudo eliminar la copia: %w", err)
	}
	return nil
}

// safeBackupPath joins dir and name rejecting any attempt to escape dir.
func safeBackupPath(dir, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) || !strings.HasSuffix(name, ".db") {
		return "", fmt.Errorf("nombre de copia no válido")
	}
	path := filepath.Join(dir, name)
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(absPath, absDir+string(os.PathSeparator)) {
		return "", fmt.Errorf("ruta de copia no válida")
	}
	return path, nil
}

// VerifyBackup opens a candidate backup read only and runs an integrity check.
func VerifyBackup(path string) error {
	q := url.Values{}
	q.Set("mode", "ro")
	q.Set("_pragma", "busy_timeout(3000)")
	dsn := (&url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("no se pudo leer la copia: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var check string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil {
		return fmt.Errorf("no se pudo verificar la copia: %w", err)
	}
	if !strings.EqualFold(check, "ok") {
		return fmt.Errorf("la copia de seguridad está corrupta (%s)", check)
	}
	var tables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('novels', 'chapters')`).Scan(&tables); err != nil {
		return fmt.Errorf("la copia no parece una base de Lorkhan Lexor: %w", err)
	}
	if tables != 2 {
		return fmt.Errorf("la copia no contiene datos de Lorkhan Lexor")
	}
	return nil
}

// RestoreBackup replaces the current database with the backup stored in dir
// under name. The current database is preserved as an extra backup first, and
// the replacement only happens after the candidate passes verification.
func (s *Store) RestoreBackup(dir, name string) error {
	src, err := safeBackupPath(dir, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(src); err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return err
	}
	if err := VerifyBackup(src); err != nil {
		return err
	}
	if s.path == ":memory:" {
		return fmt.Errorf("no se puede restaurar sobre una base en memoria")
	}

	// Preserve the current state before touching it.
	if _, err := s.CreateBackup(dir); err != nil {
		return fmt.Errorf("no se pudo preservar la base actual antes de restaurar: %w", err)
	}

	// Close the connection and flush the WAL so the main file is self
	// contained before it gets replaced.
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.db != nil {
		_, _ = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
		if err := s.db.Close(); err != nil {
			return fmt.Errorf("no se pudo cerrar la base de datos: %w", err)
		}
		s.db = nil
	}

	// Remove stale WAL sidecars of the current database.
	_ = os.Remove(s.path + "-wal")
	_ = os.Remove(s.path + "-shm")

	// Copy the backup over the live path atomically.
	tmp := s.path + ".restore"
	_ = os.Remove(tmp)
	if err := copyFile(src, tmp); err != nil {
		// The live database is closed at this point: reopen it so the
		// application keeps working with the previous data.
		_ = s.reopenLocked()
		return fmt.Errorf("no se pudo preparar la restauración: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		_ = s.reopenLocked()
		return fmt.Errorf("no se pudo reemplazar la base de datos: %w", err)
	}

	// Reopen (running migrations in case the backup comes from an older
	// version) and verify the result is usable.
	if err := s.reopenLocked(); err != nil {
		return fmt.Errorf("la restauración no pudo completarse: %w", err)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// DatabaseSize returns the size in bytes of the main database file.
func (s *Store) DatabaseSize() int64 {
	if s.path == ":memory:" {
		return 0
	}
	stat, err := os.Stat(s.path)
	if err != nil {
		return 0
	}
	return stat.Size()
}
