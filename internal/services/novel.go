package services

import (
	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/store"
)

// NovelService exposes the writing studio operations: novels, chapters,
// covers, story bible entities and writing statistics.
type NovelService struct {
	store *store.Store
}

// NewNovelService creates the studio service backed by st.
func NewNovelService(st *store.Store) *NovelService {
	return &NovelService{store: st}
}

// ListNovels returns every novel ordered by recent activity.
func (s *NovelService) ListNovels() ([]models.Novel, error) {
	novels, err := s.store.ListNovels()
	if novels == nil {
		novels = []models.Novel{}
	}
	return novels, err
}

// GetNovel returns a single novel with its counters.
func (s *NovelService) GetNovel(id int64) (models.Novel, error) {
	return s.store.GetNovel(id)
}

// CreateNovel inserts a novel together with its first chapter.
func (s *NovelService) CreateNovel(in models.NovelInput) (models.Novel, error) {
	return s.store.CreateNovel(in)
}

// UpdateNovel replaces the metadata of a novel.
func (s *NovelService) UpdateNovel(id int64, in models.NovelInput) (models.Novel, error) {
	return s.store.UpdateNovel(id, in)
}

// DeleteNovel removes a novel and everything attached to it.
func (s *NovelService) DeleteNovel(id int64) error {
	return s.store.DeleteNovel(id)
}

// GetCover returns the raw image bytes, or nil when the novel has no cover.
func (s *NovelService) GetCover(id int64) ([]byte, error) {
	data, ok, err := s.store.GetCover(id)
	if err != nil || !ok {
		return nil, err
	}
	return data, nil
}

// SetCover validates and stores a new cover image.
func (s *NovelService) SetCover(id int64, data []byte) (models.Novel, error) {
	return s.store.SetCover(id, data)
}

// RemoveCover deletes the cover of a novel.
func (s *NovelService) RemoveCover(id int64) (models.Novel, error) {
	return s.store.RemoveCover(id)
}

// ListChapters returns the chapters of a novel without their content.
func (s *NovelService) ListChapters(novelID int64) ([]models.Chapter, error) {
	chapters, err := s.store.ListChapters(novelID)
	if chapters == nil {
		chapters = []models.Chapter{}
	}
	return chapters, err
}

// GetChapter returns a chapter including its HTML content.
func (s *NovelService) GetChapter(id int64) (models.Chapter, error) {
	return s.store.GetChapter(id)
}

// CreateChapter appends a chapter at the end of the novel.
func (s *NovelService) CreateChapter(novelID int64, title string) (models.Chapter, error) {
	return s.store.CreateChapter(novelID, title)
}

// UpdateChapter saves the title and content of a chapter, updating the word
// counters. This is the autosave entry point of the editor.
func (s *NovelService) UpdateChapter(id int64, title, content string) (models.Chapter, error) {
	return s.store.UpdateChapter(id, title, content)
}

// DeleteChapter removes a chapter and renumbers the remaining ones.
func (s *NovelService) DeleteChapter(id int64) error {
	return s.store.DeleteChapter(id)
}

// ReorderChapters stores a new chapter order given the full id list.
func (s *NovelService) ReorderChapters(novelID int64, ids []int64) error {
	return s.store.ReorderChapters(novelID, ids)
}

// GetWritingStats returns the writing statistics of a novel.
func (s *NovelService) GetWritingStats(novelID int64) (models.WritingStats, error) {
	return s.store.GetWritingStats(novelID)
}

// ListEntities returns story bible entries, optionally filtered by kind.
func (s *NovelService) ListEntities(novelID int64, kind string) ([]models.Entity, error) {
	entities, err := s.store.ListEntities(novelID, kind)
	if entities == nil {
		entities = []models.Entity{}
	}
	return entities, err
}

// CreateEntity adds a story bible entry.
func (s *NovelService) CreateEntity(in models.EntityInput) (models.Entity, error) {
	return s.store.CreateEntity(in)
}

// UpdateEntity replaces a story bible entry.
func (s *NovelService) UpdateEntity(id int64, in models.EntityInput) (models.Entity, error) {
	return s.store.UpdateEntity(id, in)
}

// DeleteEntity removes a story bible entry.
func (s *NovelService) DeleteEntity(id int64) error {
	return s.store.DeleteEntity(id)
}
