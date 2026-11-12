package store

import (
	"database/sql"
	"errors"
	"fmt"

	"lorkhanlexor/internal/models"
)

const entityColumns = `id, novel_id, kind, name, role, description, position, created_at, updated_at`

func scanEntity(scanner interface{ Scan(...any) error }) (models.Entity, error) {
	var e models.Entity
	err := scanner.Scan(&e.ID, &e.NovelID, &e.Kind, &e.Name, &e.Role, &e.Description, &e.Position, &e.CreatedAt, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// ListEntities returns the story bible entries of a novel filtered by kind.
// An empty kind returns every entry ordered for display.
func (s *Store) ListEntities(novelID int64, kind string) ([]models.Entity, error) {
	if novelID <= 0 {
		return nil, ErrNotFound
	}
	db := s.database()

	var rows *sql.Rows
	var err error
	if kind == "" {
		rows, err = db.Query(`SELECT `+entityColumns+` FROM entities WHERE novel_id = ? ORDER BY kind, position, id`, novelID)
	} else {
		if !models.ValidEntityKind(kind) {
			return nil, &models.ValidationError{Field: "kind", Message: "Tipo de ficha no válido."}
		}
		rows, err = db.Query(`SELECT `+entityColumns+` FROM entities WHERE novel_id = ? AND kind = ? ORDER BY position, id`, novelID, kind)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.Entity
	for rows.Next() {
		e, err := scanEntity(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, e)
	}
	return result, rows.Err()
}

// CreateEntity inserts a new story bible entry.
func (s *Store) CreateEntity(in models.EntityInput) (models.Entity, error) {
	sanitized, err := models.SanitizeEntityInput(in)
	if err != nil {
		return models.Entity{}, err
	}
	db := s.database()

	var exists int
	if err := db.QueryRow(`SELECT 1 FROM novels WHERE id = ?`, sanitized.NovelID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Entity{}, ErrNotFound
		}
		return models.Entity{}, err
	}

	var position int
	if err := db.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM entities WHERE novel_id = ? AND kind = ?`,
		sanitized.NovelID, sanitized.Kind).Scan(&position); err != nil {
		return models.Entity{}, err
	}

	ts := now()
	res, err := db.Exec(`
		INSERT INTO entities (novel_id, kind, name, role, description, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		sanitized.NovelID, sanitized.Kind, sanitized.Name, sanitized.Role, sanitized.Description, position, ts, ts)
	if err != nil {
		return models.Entity{}, fmt.Errorf("no se pudo crear la ficha: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Entity{}, err
	}
	return scanEntity(db.QueryRow(`SELECT `+entityColumns+` FROM entities WHERE id = ?`, id))
}

// UpdateEntity replaces the editable fields of a story bible entry.
func (s *Store) UpdateEntity(id int64, in models.EntityInput) (models.Entity, error) {
	if id <= 0 {
		return models.Entity{}, ErrNotFound
	}
	sanitized, err := models.SanitizeEntityInput(in)
	if err != nil {
		return models.Entity{}, err
	}
	db := s.database()
	res, err := db.Exec(`
		UPDATE entities SET name = ?, role = ?, description = ?, updated_at = ? WHERE id = ?`,
		sanitized.Name, sanitized.Role, sanitized.Description, now(), id)
	if err != nil {
		return models.Entity{}, fmt.Errorf("no se pudo actualizar la ficha: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return models.Entity{}, ErrNotFound
	}
	return scanEntity(db.QueryRow(`SELECT `+entityColumns+` FROM entities WHERE id = ?`, id))
}

// DeleteEntity removes a story bible entry.
func (s *Store) DeleteEntity(id int64) error {
	if id <= 0 {
		return ErrNotFound
	}
	db := s.database()
	res, err := db.Exec(`DELETE FROM entities WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("no se pudo eliminar la ficha: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrNotFound
	}
	return nil
}
