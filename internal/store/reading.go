package store

import (
	"database/sql"
	"errors"
	"strings"

	"lorkhanlexor/internal/models"
)

// SearchNovels returns novels matching a title/author query and an optional
// genre filter, ordered by recent activity. Both filters are optional.
func (s *Store) SearchNovels(query, genre string) ([]models.Novel, error) {
	db := s.database()

	query = strings.TrimSpace(query)
	genre = strings.TrimSpace(genre)

	var rows *sql.Rows
	var err error
	if query == "" && genre == "" {
		rows, err = db.Query(`SELECT ` + novelColumns + ` FROM novels ORDER BY updated_at DESC, id DESC`)
	} else if query == "" {
		rows, err = db.Query(`SELECT `+novelColumns+` FROM novels
			WHERE genre = ? COLLATE NOCASE ORDER BY updated_at DESC, id DESC`, genre)
	} else if genre == "" {
		pattern := "%" + escapeLike(query) + "%"
		rows, err = db.Query(`SELECT `+novelColumns+` FROM novels
			WHERE title LIKE ? ESCAPE '\' OR author LIKE ? ESCAPE '\'
			ORDER BY updated_at DESC, id DESC`, pattern, pattern)
	} else {
		pattern := "%" + escapeLike(query) + "%"
		rows, err = db.Query(`SELECT `+novelColumns+` FROM novels
			WHERE (title LIKE ? ESCAPE '\' OR author LIKE ? ESCAPE '\')
			  AND genre = ? COLLATE NOCASE
			ORDER BY updated_at DESC, id DESC`, pattern, pattern, genre)
	}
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

// ListGenres returns the distinct genres present in the library.
func (s *Store) ListGenres() ([]string, error) {
	db := s.database()
	rows, err := db.Query(`SELECT DISTINCT genre FROM novels WHERE genre <> '' ORDER BY genre COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		result = append(result, g)
	}
	return result, rows.Err()
}

// GetProgress returns the saved reading position of a novel. When nothing has
// been recorded yet the returned Progress has Has == false.
func (s *Store) GetProgress(novelID int64) (models.Progress, error) {
	progress := models.Progress{Has: false, NovelID: novelID}
	if novelID <= 0 {
		return progress, ErrNotFound
	}
	db := s.database()
	var completed int
	err := db.QueryRow(`
		SELECT chapter_id, chapter_position, ratio, completed, updated_at
		FROM reading_progress WHERE novel_id = ?`, novelID).
		Scan(&progress.ChapterID, &progress.ChapterPosition, &progress.Ratio, &completed, &progress.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return progress, nil
	}
	if err != nil {
		return progress, err
	}
	progress.Has = true
	progress.Completed = completed != 0
	return progress, nil
}

// SaveProgress stores the reading position of a novel. The chapter must belong
// to the novel. The ratio is clamped to [0,1].
func (s *Store) SaveProgress(novelID, chapterID int64, ratio float64) (models.Progress, error) {
	if novelID <= 0 || chapterID <= 0 {
		return models.Progress{}, ErrNotFound
	}
	clamped, err := clampRatio(ratio)
	if err != nil {
		return models.Progress{}, &models.ValidationError{Field: "ratio", Message: err.Error()}
	}
	db := s.database()

	var position int
	err = db.QueryRow(`SELECT position FROM chapters WHERE id = ? AND novel_id = ?`, chapterID, novelID).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Progress{}, ErrNotFound
	}
	if err != nil {
		return models.Progress{}, err
	}

	var lastPosition sql.NullInt64
	if err := db.QueryRow(`SELECT MAX(position) FROM chapters WHERE novel_id = ?`, novelID).Scan(&lastPosition); err != nil {
		return models.Progress{}, err
	}
	completed := 0
	if clamped >= 0.995 && lastPosition.Valid && int64(position) == lastPosition.Int64 {
		completed = 1
	}

	ts := now()
	if _, err := db.Exec(`
		INSERT INTO reading_progress (novel_id, chapter_id, chapter_position, ratio, completed, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(novel_id) DO UPDATE SET
			chapter_id = excluded.chapter_id,
			chapter_position = excluded.chapter_position,
			ratio = excluded.ratio,
			completed = excluded.completed,
			updated_at = excluded.updated_at`,
		novelID, chapterID, position, clamped, completed, ts); err != nil {
		return models.Progress{}, errors.New("no se pudo guardar el progreso de lectura")
	}
	return s.GetProgress(novelID)
}

// AddBookmark creates a bookmark for a reading position.
func (s *Store) AddBookmark(in models.BookmarkInput) (models.Bookmark, error) {
	sanitized, err := models.SanitizeBookmarkInput(in)
	if err != nil {
		return models.Bookmark{}, err
	}
	clamped, err := clampRatio(sanitized.Ratio)
	if err != nil {
		return models.Bookmark{}, err
	}
	db := s.database()
	var exists int
	err = db.QueryRow(`SELECT 1 FROM chapters WHERE id = ? AND novel_id = ?`, sanitized.ChapterID, sanitized.NovelID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Bookmark{}, ErrNotFound
	}
	if err != nil {
		return models.Bookmark{}, err
	}

	ts := now()
	res, err := db.Exec(`
		INSERT INTO bookmarks (novel_id, chapter_id, label, excerpt, ratio, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		sanitized.NovelID, sanitized.ChapterID, sanitized.Label, sanitized.Excerpt, clamped, ts)
	if err != nil {
		return models.Bookmark{}, errors.New("no se pudo crear el marcador")
	}
	id, err := res.LastInsertId()
	if err != nil {
		return models.Bookmark{}, err
	}
	return s.GetBookmark(id)
}

func (s *Store) GetBookmark(id int64) (models.Bookmark, error) {
	db := s.database()
	var b models.Bookmark
	err := db.QueryRow(`
		SELECT b.id, b.novel_id, b.chapter_id, COALESCE(c.title, ''), b.label, b.excerpt, b.ratio, b.created_at
		FROM bookmarks b LEFT JOIN chapters c ON c.id = b.chapter_id
		WHERE b.id = ?`, id).
		Scan(&b.ID, &b.NovelID, &b.ChapterID, &b.ChapterTitle, &b.Label, &b.Excerpt, &b.Ratio, &b.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return b, ErrNotFound
	}
	return b, err
}

// ListBookmarks returns the bookmarks of a novel, most recent first.
func (s *Store) ListBookmarks(novelID int64) ([]models.Bookmark, error) {
	if novelID <= 0 {
		return nil, ErrNotFound
	}
	db := s.database()
	rows, err := db.Query(`
		SELECT b.id, b.novel_id, b.chapter_id, COALESCE(c.title, ''), b.label, b.excerpt, b.ratio, b.created_at
		FROM bookmarks b LEFT JOIN chapters c ON c.id = b.chapter_id
		WHERE b.novel_id = ? ORDER BY b.created_at DESC, b.id DESC`, novelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.Bookmark
	for rows.Next() {
		var b models.Bookmark
		if err := rows.Scan(&b.ID, &b.NovelID, &b.ChapterID, &b.ChapterTitle, &b.Label, &b.Excerpt, &b.Ratio, &b.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, b)
	}
	return result, rows.Err()
}

// DeleteBookmark removes a bookmark.
func (s *Store) DeleteBookmark(id int64) error {
	if id <= 0 {
		return ErrNotFound
	}
	db := s.database()
	res, err := db.Exec(`DELETE FROM bookmarks WHERE id = ?`, id)
	if err != nil {
		return errors.New("no se pudo eliminar el marcador")
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrNotFound
	}
	return nil
}

// GetResumePoint returns the most recently updated reading position across the
// whole library, used by the home panel's "continue reading" shortcut.
func (s *Store) GetResumePoint() (models.ResumePoint, error) {
	resume := models.ResumePoint{Has: false}
	db := s.database()
	err := db.QueryRow(`
		SELECT p.novel_id, p.chapter_id, n.title, COALESCE(c.title, ''), p.ratio, p.updated_at
		FROM reading_progress p
		JOIN novels n ON n.id = p.novel_id
		LEFT JOIN chapters c ON c.id = p.chapter_id
		WHERE p.completed = 0
		ORDER BY p.updated_at DESC LIMIT 1`).
		Scan(&resume.NovelID, &resume.ChapterID, &resume.NovelTitle, &resume.ChapterTitle, &resume.Ratio, &resume.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return resume, nil
	}
	if err != nil {
		return resume, err
	}
	resume.Has = true
	return resume, nil
}
