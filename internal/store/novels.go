package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/textutil"
)

const novelColumns = `id, title, author, genre, synopsis, status, cover IS NOT NULL AS has_cover,
	word_count, created_at, updated_at`

func scanNovel(scanner interface{ Scan(...any) error }) (models.Novel, error) {
	var n models.Novel
	var hasCover bool
	err := scanner.Scan(&n.ID, &n.Title, &n.Author, &n.Genre, &n.Synopsis, &n.Status,
		&hasCover, &n.WordCount, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	n.HasCover = hasCover
	return n, nil
}

func (s *Store) novelWithCounts(n models.Novel) models.Novel {
	db := s.database()
	_ = db.QueryRow(`SELECT COUNT(*) FROM chapters WHERE novel_id = ?`, n.ID).Scan(&n.ChapterCount)
	return n
}

// ListNovels returns every novel ordered by recent activity.
func (s *Store) ListNovels() ([]models.Novel, error) {
	db := s.database()
	rows, err := db.Query(`SELECT ` + novelColumns + ` FROM novels ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.Novel
	for rows.Next() {
		n, err := scanNovel(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// Enrich only after closing the cursor: the single-connection pool
	// deadlocks if a nested query runs while rows are still open.
	for i := range result {
		result[i] = s.novelWithCounts(result[i])
	}
	return result, nil
}

// GetNovel returns a single novel by id.
func (s *Store) GetNovel(id int64) (models.Novel, error) {
	if id <= 0 {
		return models.Novel{}, ErrNotFound
	}
	db := s.database()
	n, err := scanNovel(db.QueryRow(`SELECT `+novelColumns+` FROM novels WHERE id = ?`, id))
	if err != nil {
		return models.Novel{}, err
	}
	return s.novelWithCounts(n), nil
}

// CreateNovel inserts a new novel together with its first chapter.
func (s *Store) CreateNovel(in models.NovelInput) (models.Novel, error) {
	sanitized, err := models.SanitizeNovelInput(in)
	if err != nil {
		return models.Novel{}, err
	}

	db := s.database()
	tx, err := db.Begin()
	if err != nil {
		return models.Novel{}, err
	}
	defer func() { _ = tx.Rollback() }()

	ts := now()
	res, err := tx.Exec(`
		INSERT INTO novels (title, author, genre, synopsis, status, word_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		sanitized.Title, sanitized.Author, sanitized.Genre, sanitized.Synopsis, sanitized.Status, ts, ts)
	if err != nil {
		return models.Novel{}, fmt.Errorf("no se pudo crear la novela: %w", err)
	}
	novelID, err := res.LastInsertId()
	if err != nil {
		return models.Novel{}, err
	}
	if _, err := tx.Exec(`
		INSERT INTO chapters (novel_id, title, position, content, words, created_at, updated_at)
		VALUES (?, 'Capítulo 1', 0, '', 0, ?, ?)`, novelID, ts, ts); err != nil {
		return models.Novel{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Novel{}, err
	}
	return s.GetNovel(novelID)
}

// UpdateNovel replaces the editable metadata of a novel.
func (s *Store) UpdateNovel(id int64, in models.NovelInput) (models.Novel, error) {
	sanitized, err := models.SanitizeNovelInput(in)
	if err != nil {
		return models.Novel{}, err
	}
	db := s.database()
	res, err := db.Exec(`
		UPDATE novels SET title = ?, author = ?, genre = ?, synopsis = ?, status = ?, updated_at = ?
		WHERE id = ?`,
		sanitized.Title, sanitized.Author, sanitized.Genre, sanitized.Synopsis, sanitized.Status, now(), id)
	if err != nil {
		return models.Novel{}, fmt.Errorf("no se pudo actualizar la novela: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return models.Novel{}, ErrNotFound
	}
	return s.GetNovel(id)
}

// DeleteNovel removes a novel and all data belonging to it.
func (s *Store) DeleteNovel(id int64) error {
	db := s.database()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.Exec(`DELETE FROM novels WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("no se pudo eliminar la novela: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrNotFound
	}
	return tx.Commit()
}

// GetCover returns the raw cover image bytes of a novel.
func (s *Store) GetCover(id int64) ([]byte, bool, error) {
	db := s.database()
	var data []byte
	err := db.QueryRow(`SELECT cover FROM novels WHERE id = ?`, id).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, err
	}
	return data, len(data) > 0, nil
}

// SetCover stores the cover image bytes of a novel.
func (s *Store) SetCover(id int64, data []byte) (models.Novel, error) {
	if err := validateCover(data); err != nil {
		return models.Novel{}, err
	}
	db := s.database()
	res, err := db.Exec(`UPDATE novels SET cover = ?, updated_at = ? WHERE id = ?`, data, now(), id)
	if err != nil {
		return models.Novel{}, fmt.Errorf("no se pudo guardar la portada: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return models.Novel{}, ErrNotFound
	}
	return s.GetNovel(id)
}

// RemoveCover deletes the cover image of a novel.
func (s *Store) RemoveCover(id int64) (models.Novel, error) {
	db := s.database()
	res, err := db.Exec(`UPDATE novels SET cover = NULL, updated_at = ? WHERE id = ?`, now(), id)
	if err != nil {
		return models.Novel{}, err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return models.Novel{}, ErrNotFound
	}
	return s.GetNovel(id)
}

const chapterColumns = `id, novel_id, title, position, content, words, created_at, updated_at`

func scanChapter(scanner interface{ Scan(...any) error }) (models.Chapter, error) {
	var c models.Chapter
	err := scanner.Scan(&c.ID, &c.NovelID, &c.Title, &c.Position, &c.Content, &c.Words, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// ListChapters returns the chapters of a novel without their content.
func (s *Store) ListChapters(novelID int64) ([]models.Chapter, error) {
	if novelID <= 0 {
		return nil, ErrNotFound
	}
	db := s.database()
	rows, err := db.Query(`SELECT `+chapterColumns+` FROM chapters WHERE novel_id = ? ORDER BY position, id`, novelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.Chapter
	for rows.Next() {
		c, err := scanChapter(rows)
		if err != nil {
			return nil, err
		}
		c.Content = ""
		result = append(result, c)
	}
	return result, rows.Err()
}

// GetChapter returns a chapter including its content.
func (s *Store) GetChapter(id int64) (models.Chapter, error) {
	if id <= 0 {
		return models.Chapter{}, ErrNotFound
	}
	db := s.database()
	return scanChapter(db.QueryRow(`SELECT `+chapterColumns+` FROM chapters WHERE id = ?`, id))
}

// CreateChapter appends a chapter to a novel at the end of the structure.
func (s *Store) CreateChapter(novelID int64, title string) (models.Chapter, error) {
	if novelID <= 0 {
		return models.Chapter{}, ErrNotFound
	}
	db := s.database()

	// Ensure the novel exists.
	var exists int
	if err := db.QueryRow(`SELECT 1 FROM novels WHERE id = ?`, novelID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Chapter{}, ErrNotFound
		}
		return models.Chapter{}, err
	}

	title = sanitizeChapterTitle(title)
	ts := now()
	var position int
	err := db.QueryRow(`SELECT COALESCE(MAX(position) + 1, 0) FROM chapters WHERE novel_id = ?`, novelID).Scan(&position)
	if err != nil {
		return models.Chapter{}, err
	}
	res, err := db.Exec(`
		INSERT INTO chapters (novel_id, title, position, content, words, created_at, updated_at)
		VALUES (?, ?, ?, '', 0, ?, ?)`, novelID, title, position, ts, ts)
	if err != nil {
		return models.Chapter{}, fmt.Errorf("no se pudo crear el capítulo: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Chapter{}, err
	}
	if _, err := db.Exec(`UPDATE novels SET updated_at = ? WHERE id = ?`, ts, novelID); err != nil {
		return models.Chapter{}, err
	}
	return s.GetChapter(id)
}

// sanitizeChapterTitle trims a title and applies the default when empty.
func sanitizeChapterTitle(title string) string {
	if result := sanitizeStoredTitle(title); result != "" {
		return result
	}
	return "Capítulo sin título"
}

// sanitizeStoredTitle trims a stored title and enforces the length limit while
// preserving an empty value, which the UI renders with a placeholder.
func sanitizeStoredTitle(title string) string {
	runes := []rune(strings.TrimSpace(title))
	if len(runes) > models.MaxTitleRunes() {
		return string(runes[:models.MaxTitleRunes()])
	}
	return string(runes)
}

// UpdateChapter saves the title and content of a chapter, keeping the word
// counters of the chapter and its novel up to date.
func (s *Store) UpdateChapter(id int64, title, content string) (models.Chapter, error) {
	if id <= 0 {
		return models.Chapter{}, ErrNotFound
	}
	if len(content) > models.MaxContentBytes {
		return models.Chapter{}, &models.ValidationError{Field: "content", Message: "El capítulo supera el tamaño máximo permitido."}
	}
	title = sanitizeStoredTitle(title)
	db := s.database()
	tx, err := db.Begin()
	if err != nil {
		return models.Chapter{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var oldWords, novelID int64
	err = tx.QueryRow(`SELECT words, novel_id FROM chapters WHERE id = ?`, id).Scan(&oldWords, &novelID)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Chapter{}, ErrNotFound
	}
	if err != nil {
		return models.Chapter{}, err
	}

	words, _, _ := textutil.Stats(content)
	ts := now()
	if _, err := tx.Exec(`UPDATE chapters SET title = ?, content = ?, words = ?, updated_at = ? WHERE id = ?`,
		title, content, words, ts, id); err != nil {
		return models.Chapter{}, fmt.Errorf("no se pudo guardar el capítulo: %w", err)
	}
	delta := int64(words) - oldWords
	if _, err := tx.Exec(`UPDATE novels SET word_count = word_count + ?, updated_at = ? WHERE id = ?`,
		delta, ts, novelID); err != nil {
		return models.Chapter{}, err
	}
	if _, err := tx.Exec(`
		INSERT INTO daily_words (novel_id, day, delta) VALUES (?, ?, ?)
		ON CONFLICT(novel_id, day) DO UPDATE SET delta = delta + excluded.delta`,
		novelID, today(), delta); err != nil {
		return models.Chapter{}, err
	}
	if err := tx.Commit(); err != nil {
		return models.Chapter{}, err
	}
	return s.GetChapter(id)
}

// DeleteChapter removes a chapter and keeps the remaining structure ordered.
func (s *Store) DeleteChapter(id int64) error {
	if id <= 0 {
		return ErrNotFound
	}
	db := s.database()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var position, novelID, words int64
	err = tx.QueryRow(`SELECT position, novel_id, words FROM chapters WHERE id = ?`, id).Scan(&position, &novelID, &words)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	// Read progress before deleting the chapter (cascade would remove it).
	var progressChapter int64
	err = tx.QueryRow(`SELECT chapter_id FROM reading_progress WHERE novel_id = ?`, novelID).Scan(&progressChapter)
	hasProgress := err == nil
	repointProgress := hasProgress && progressChapter == id
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// Determine substitute before deletion: prefer next by position, else previous.
	var nextID, nextPosOrig int64
	hasNext := false
	if repointProgress {
		err = tx.QueryRow(`
			SELECT id, position FROM chapters
			WHERE novel_id = ? AND id <> ? AND position > ?
			ORDER BY position, id LIMIT 1`, novelID, id, position).Scan(&nextID, &nextPosOrig)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRow(`
				SELECT id, position FROM chapters
				WHERE novel_id = ? AND id <> ? AND position < ?
				ORDER BY position DESC, id DESC LIMIT 1`, novelID, id, position).Scan(&nextID, &nextPosOrig)
		}
		if err == nil {
			hasNext = true
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}

	if _, err := tx.Exec(`DELETE FROM chapters WHERE id = ?`, id); err != nil {
		return fmt.Errorf("no se pudo eliminar el capítulo: %w", err)
	}
	if _, err := tx.Exec(`UPDATE chapters SET position = position - 1 WHERE novel_id = ? AND position > ?`,
		novelID, position); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE novels SET word_count = MAX(0, word_count - ?), updated_at = ? WHERE id = ?`,
		words, now(), novelID); err != nil {
		return err
	}

	if repointProgress && hasNext {
		nextPos := nextPosOrig
		if nextPosOrig > position {
			nextPos = nextPosOrig - 1
		}
		if _, err := tx.Exec(`
			INSERT INTO reading_progress (novel_id, chapter_id, chapter_position, ratio, completed, updated_at)
			VALUES (?, ?, ?, 0, 0, ?)
			ON CONFLICT(novel_id) DO UPDATE SET chapter_id = excluded.chapter_id, chapter_position = excluded.chapter_position, ratio = 0, completed = 0, updated_at = excluded.updated_at`,
			novelID, nextID, nextPos, now()); err != nil {
			return err
		}
	} else if hasProgress && !repointProgress {
		// Progress points to a surviving chapter: keep chapter_id, ratio and
		// completed, but refresh chapter_position to its real position after
		// compaction without touching updated_at.
		var realPos int
		err = tx.QueryRow(`SELECT position FROM chapters WHERE id = ?`, progressChapter).Scan(&realPos)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE reading_progress SET chapter_position = ? WHERE novel_id = ?`, realPos, novelID); err != nil {
			return err
		}
	}
	// If the deleted chapter was the only one, cascade already removed progress.

	return tx.Commit()
}

// ReorderChapters stores a new chapter order given by the full list of ids.
func (s *Store) ReorderChapters(novelID int64, ids []int64) error {
	if novelID <= 0 || len(ids) == 0 {
		return &models.ValidationError{Message: "Orden de capítulos no válido."}
	}
	db := s.database()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.Query(`SELECT id FROM chapters WHERE novel_id = ?`, novelID)
	if err != nil {
		return err
	}
	existing := make(map[int64]bool)
	var count int
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		existing[id] = true
		count++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if count != len(ids) {
		return &models.ValidationError{Message: "El orden recibido no corresponde a los capítulos de la novela."}
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if !existing[id] || seen[id] {
			return &models.ValidationError{Message: "El orden recibido no corresponde a los capítulos de la novela."}
		}
		seen[id] = true
	}
	for pos, id := range ids {
		if _, err := tx.Exec(`UPDATE chapters SET position = ? WHERE id = ? AND novel_id = ?`, pos, id, novelID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE novels SET updated_at = ? WHERE id = ?`, now(), novelID); err != nil {
		return err
	}
	return tx.Commit()
}
