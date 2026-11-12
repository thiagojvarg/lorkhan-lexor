package services

import (
	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/store"
)

// ReaderService exposes the reading library: search, progress, bookmarks and
// the reading preferences of the user.
type ReaderService struct {
	store *store.Store
}

// NewReaderService creates the reader service backed by st.
func NewReaderService(st *store.Store) *ReaderService {
	return &ReaderService{store: st}
}

// SearchNovels filters the library by free text and/or genre.
func (s *ReaderService) SearchNovels(query, genre string) ([]models.Novel, error) {
	novels, err := s.store.SearchNovels(query, genre)
	if novels == nil {
		novels = []models.Novel{}
	}
	return novels, err
}

// ListGenres returns the distinct genres present in the library.
func (s *ReaderService) ListGenres() ([]string, error) {
	genres, err := s.store.ListGenres()
	if genres == nil {
		genres = []string{}
	}
	return genres, err
}

// LibraryStats returns the global counters of the home panel.
func (s *ReaderService) LibraryStats() (models.LibraryStats, error) {
	novels, chapters, words, err := s.store.LibraryCounts()
	if err != nil {
		return models.LibraryStats{}, err
	}
	return models.LibraryStats{Novels: novels, Chapters: chapters, Words: words}, nil
}

// GetResumePoint returns the last unfinished reading position, if any.
func (s *ReaderService) GetResumePoint() (models.ResumePoint, error) {
	return s.store.GetResumePoint()
}

// GetProgress returns the stored progress of a novel.
func (s *ReaderService) GetProgress(novelID int64) (models.Progress, error) {
	return s.store.GetProgress(novelID)
}

// SaveProgress stores the current chapter and scroll ratio of a novel.
func (s *ReaderService) SaveProgress(novelID, chapterID int64, ratio float64) (models.Progress, error) {
	return s.store.SaveProgress(novelID, chapterID, ratio)
}

// ListChapters returns the chapters of a novel without their content.
func (s *ReaderService) ListChapters(novelID int64) ([]models.Chapter, error) {
	chapters, err := s.store.ListChapters(novelID)
	if chapters == nil {
		chapters = []models.Chapter{}
	}
	return chapters, err
}

// GetChapter returns a chapter including its HTML content.
func (s *ReaderService) GetChapter(id int64) (models.Chapter, error) {
	return s.store.GetChapter(id)
}

// AddBookmark creates a bookmark for a reading position.
func (s *ReaderService) AddBookmark(in models.BookmarkInput) (models.Bookmark, error) {
	return s.store.AddBookmark(in)
}

// ListBookmarks returns the bookmarks of a novel, newest first.
func (s *ReaderService) ListBookmarks(novelID int64) ([]models.Bookmark, error) {
	bookmarks, err := s.store.ListBookmarks(novelID)
	if bookmarks == nil {
		bookmarks = []models.Bookmark{}
	}
	return bookmarks, err
}

// DeleteBookmark removes a bookmark.
func (s *ReaderService) DeleteBookmark(id int64) error {
	return s.store.DeleteBookmark(id)
}

// GetReaderSettings returns the stored reading preferences or the defaults.
func (s *ReaderService) GetReaderSettings() (models.ReaderSettings, error) {
	settings := models.DefaultReaderSettings()
	_, err := loadSetting(s.store, settingReader, &settings)
	if err != nil {
		return models.ReaderSettings{}, err
	}
	return settings.Sanitize(), nil
}

// SetReaderSettings validates and stores the reading preferences.
func (s *ReaderService) SetReaderSettings(in models.ReaderSettings) (models.ReaderSettings, error) {
	sanitized := in.Sanitize()
	if err := saveSetting(s.store, settingReader, sanitized); err != nil {
		return models.ReaderSettings{}, err
	}
	return sanitized, nil
}
