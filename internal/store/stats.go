package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/textutil"
)

// statsWindow is the number of days included in the daily activity series.
const statsWindow = 30

// GetWritingStats aggregates the writing statistics of a novel.
func (s *Store) GetWritingStats(novelID int64) (models.WritingStats, error) {
	stats := models.WritingStats{
		NovelID:  novelID,
		Daily:    make([]models.DailyWords, 0, statsWindow),
		Chapters: []models.ChapterStat{},
	}
	if novelID <= 0 {
		return stats, ErrNotFound
	}
	db := s.database()

	err := db.QueryRow(`SELECT word_count, updated_at FROM novels WHERE id = ?`, novelID).
		Scan(&stats.TotalWords, &stats.LastUpdated)
	if errors.Is(err, sql.ErrNoRows) {
		return stats, ErrNotFound
	}
	if err != nil {
		return stats, err
	}

	// Chapter breakdown and text totals.
	rows, err := db.Query(`SELECT id, title, position, content FROM chapters WHERE novel_id = ? ORDER BY position, id`, novelID)
	if err != nil {
		return stats, err
	}
	for rows.Next() {
		var id, position int
		var title, content string
		if err := rows.Scan(&id, &title, &position, &content); err != nil {
			rows.Close()
			return stats, err
		}
		words, chars, paragraphs := textutil.Stats(content)
		stats.TotalCharacters += chars
		stats.Paragraphs += paragraphs
		stats.ChapterCount++
		if title == "" {
			title = fmt.Sprintf("Capítulo %d", position+1)
		}
		stats.Chapters = append(stats.Chapters, models.ChapterStat{
			ID: int64(id), Title: title, Position: position, Words: words,
		})
	}
	if err := rows.Close(); err != nil {
		return stats, err
	}
	if err := rows.Err(); err != nil {
		return stats, err
	}

	// Daily series for the last statsWindow days (zero filled).
	daily := make(map[string]int, statsWindow)
	dayRows, err := db.Query(`SELECT day, delta FROM daily_words WHERE novel_id = ?`, novelID)
	if err != nil {
		return stats, err
	}
	for dayRows.Next() {
		var day string
		var delta int
		if err := dayRows.Scan(&day, &delta); err != nil {
			dayRows.Close()
			return stats, err
		}
		daily[day] = delta
	}
	if err := dayRows.Close(); err != nil {
		return stats, err
	}
	if err := dayRows.Err(); err != nil {
		return stats, err
	}

	today := time.Now()
	for i := statsWindow - 1; i >= 0; i-- {
		day := today.AddDate(0, 0, -i).Format("2006-01-02")
		delta := daily[day]
		stats.Daily = append(stats.Daily, models.DailyWords{Day: day, Words: delta})
		if i == 0 {
			stats.WordsToday = delta
		}
	}
	for _, delta := range daily {
		if delta != 0 {
			stats.ActiveDays++
		}
	}
	return stats, nil
}

// LibraryCounts returns global counters for the home panel.
func (s *Store) LibraryCounts() (novels, chapters, totalWords int, err error) {
	db := s.database()
	if err = db.QueryRow(`SELECT COUNT(*) FROM novels`).Scan(&novels); err != nil {
		return novels, chapters, totalWords, err
	}
	if err = db.QueryRow(`SELECT COUNT(*) FROM chapters`).Scan(&chapters); err != nil {
		return novels, chapters, totalWords, err
	}
	if err = db.QueryRow(`SELECT COALESCE(SUM(word_count), 0) FROM novels`).Scan(&totalWords); err != nil {
		return novels, chapters, totalWords, err
	}
	return novels, chapters, totalWords, nil
}
