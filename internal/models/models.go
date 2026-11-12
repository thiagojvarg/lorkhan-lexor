// Package models defines the data structures shared between the Go backend
// and the TypeScript frontend through Wails bindings.
package models

import (
	"fmt"
	"strings"
)

// Novel publication statuses.
const (
	StatusDraft     = "borrador"
	StatusWriting   = "escritura"
	StatusRevision  = "revision"
	StatusPublished = "publicado"
)

// Statuses returns the list of valid publication statuses.
func Statuses() []string {
	return []string{StatusDraft, StatusWriting, StatusRevision, StatusPublished}
}

// ValidStatus reports whether the given publication status is known.
func ValidStatus(status string) bool {
	for _, s := range Statuses() {
		if s == status {
			return true
		}
	}
	return false
}

// Entity kinds supported by the story bible of each novel.
const (
	EntityCharacter = "personaje"
	EntityPlace     = "lugar"
	EntityEvent     = "acontecimiento"
	EntityNote      = "nota"
)

// ValidEntityKind reports whether the given entity kind is known.
func ValidEntityKind(kind string) bool {
	switch kind {
	case EntityCharacter, EntityPlace, EntityEvent, EntityNote:
		return true
	}
	return false
}

// ValidationError describes a problem with user provided input. Its message is
// safe to display directly in the UI.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + ": " + e.Message
}

// invalid builds a Spanish validation message for the given field.
func invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}

const (
	maxTitleLen    = 300
	maxNameLen     = 200
	maxShortLen    = 200
	maxSynopsisLen = 40000
	maxTextLen     = 40000
	maxExcerptLen  = 600
)

// MaxTitleRunes returns the maximum allowed length for titles.
func MaxTitleRunes() int { return maxTitleLen }

// MaxContentBytes is the maximum allowed size of a chapter's HTML content.
const MaxContentBytes = 5 << 20 // 5 MiB

// Novel is a work stored in the local library.
type Novel struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	Author       string `json:"author"`
	Genre        string `json:"genre"`
	Synopsis     string `json:"synopsis"`
	Status       string `json:"status"`
	HasCover     bool   `json:"hasCover"`
	WordCount    int    `json:"wordCount"`
	ChapterCount int    `json:"chapterCount"`
	CreatedAt    string `json:"createdAt"`
	UpdatedAt    string `json:"updatedAt"`
}

// NovelInput carries the editable metadata of a novel.
type NovelInput struct {
	Title    string `json:"title"`
	Author   string `json:"author"`
	Genre    string `json:"genre"`
	Synopsis string `json:"synopsis"`
	Status   string `json:"status"`
}

// Sanitize validates and trims a NovelInput.
func SanitizeNovelInput(in NovelInput) (NovelInput, error) {
	out := NovelInput{
		Title:    strings.TrimSpace(in.Title),
		Author:   strings.TrimSpace(in.Author),
		Genre:    strings.TrimSpace(in.Genre),
		Synopsis: strings.TrimSpace(in.Synopsis),
		Status:   strings.TrimSpace(in.Status),
	}
	if out.Title == "" {
		return out, invalid("title", "El título no puede estar vacío.")
	}
	if len([]rune(out.Title)) > maxTitleLen {
		return out, invalid("title", fmt.Sprintf("El título no puede superar los %d caracteres.", maxTitleLen))
	}
	if len([]rune(out.Author)) > maxShortLen {
		return out, invalid("author", fmt.Sprintf("El autor no puede superar los %d caracteres.", maxShortLen))
	}
	if len([]rune(out.Genre)) > maxShortLen {
		return out, invalid("genre", fmt.Sprintf("El género no puede superar los %d caracteres.", maxShortLen))
	}
	if len([]rune(out.Synopsis)) > maxSynopsisLen {
		return out, invalid("synopsis", fmt.Sprintf("La sinopsis no puede superar los %d caracteres.", maxSynopsisLen))
	}
	if out.Status == "" {
		out.Status = StatusDraft
	}
	if !ValidStatus(out.Status) {
		return out, invalid("status", "Estado de publicación no válido.")
	}
	return out, nil
}

// Chapter is a single chapter of a novel.
type Chapter struct {
	ID        int64  `json:"id"`
	NovelID   int64  `json:"novelID"`
	Title     string `json:"title"`
	Position  int    `json:"position"`
	Content   string `json:"content"`
	Words     int    `json:"words"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Entity is an entry of the story bible (character, place, event or note).
type Entity struct {
	ID          int64  `json:"id"`
	NovelID     int64  `json:"novelID"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	Description string `json:"description"`
	Position    int    `json:"position"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// EntityInput carries the editable fields of an entity.
type EntityInput struct {
	NovelID     int64  `json:"novelID"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	Description string `json:"description"`
}

// Sanitize validates and trims an EntityInput.
func SanitizeEntityInput(in EntityInput) (EntityInput, error) {
	out := EntityInput{
		NovelID:     in.NovelID,
		Kind:        strings.TrimSpace(in.Kind),
		Name:        strings.TrimSpace(in.Name),
		Role:        strings.TrimSpace(in.Role),
		Description: strings.TrimSpace(in.Description),
	}
	if out.NovelID <= 0 {
		return out, invalid("novelID", "Novela no válida.")
	}
	if !ValidEntityKind(out.Kind) {
		return out, invalid("kind", "Tipo de ficha no válido.")
	}
	if out.Name == "" {
		return out, invalid("name", "El nombre no puede estar vacío.")
	}
	if len([]rune(out.Name)) > maxNameLen {
		return out, invalid("name", fmt.Sprintf("El nombre no puede superar los %d caracteres.", maxNameLen))
	}
	if len([]rune(out.Role)) > maxShortLen {
		return out, invalid("role", fmt.Sprintf("El rol no puede superar los %d caracteres.", maxShortLen))
	}
	if len([]rune(out.Description)) > maxTextLen {
		return out, invalid("description", fmt.Sprintf("La descripción no puede superar los %d caracteres.", maxTextLen))
	}
	return out, nil
}

// DailyWords records the word delta added on a given day.
type DailyWords struct {
	Day   string `json:"day"`
	Words int    `json:"words"`
}

// ChapterStat is the word count contribution of one chapter.
type ChapterStat struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
	Words    int    `json:"words"`
}

// WritingStats aggregates writing statistics for a novel.
type WritingStats struct {
	NovelID         int64         `json:"novelID"`
	TotalWords      int           `json:"totalWords"`
	TotalCharacters int           `json:"totalCharacters"`
	Paragraphs      int           `json:"paragraphs"`
	ChapterCount    int           `json:"chapterCount"`
	WordsToday      int           `json:"wordsToday"`
	ActiveDays      int           `json:"activeDays"`
	Daily           []DailyWords  `json:"daily"`
	Chapters        []ChapterStat `json:"chapters"`
	LastUpdated     string        `json:"lastUpdated"`
}

// LibraryStats holds the global counters shown in the library home panel.
type LibraryStats struct {
	Novels   int `json:"novels"`
	Chapters int `json:"chapters"`
	Words    int `json:"words"`
}

// Progress stores the reading position of a novel.
type Progress struct {
	Has             bool    `json:"has"`
	NovelID         int64   `json:"novelID"`
	ChapterID       int64   `json:"chapterID"`
	ChapterPosition int     `json:"chapterPosition"`
	Ratio           float64 `json:"ratio"`
	Completed       bool    `json:"completed"`
	UpdatedAt       string  `json:"updatedAt"`
}

// Bookmark marks a saved reading position inside a chapter.
type Bookmark struct {
	ID           int64   `json:"id"`
	NovelID      int64   `json:"novelID"`
	ChapterID    int64   `json:"chapterID"`
	ChapterTitle string  `json:"chapterTitle"`
	Label        string  `json:"label"`
	Excerpt      string  `json:"excerpt"`
	Ratio        float64 `json:"ratio"`
	CreatedAt    string  `json:"createdAt"`
}

// BookmarkInput carries the editable fields of a bookmark.
type BookmarkInput struct {
	NovelID   int64   `json:"novelID"`
	ChapterID int64   `json:"chapterID"`
	Label     string  `json:"label"`
	Excerpt   string  `json:"excerpt"`
	Ratio     float64 `json:"ratio"`
}

// Sanitize validates and trims a BookmarkInput.
func SanitizeBookmarkInput(in BookmarkInput) (BookmarkInput, error) {
	out := BookmarkInput{
		NovelID:   in.NovelID,
		ChapterID: in.ChapterID,
		Label:     strings.TrimSpace(in.Label),
		Excerpt:   strings.TrimSpace(in.Excerpt),
		Ratio:     in.Ratio,
	}
	if out.NovelID <= 0 || out.ChapterID <= 0 {
		return out, invalid("", "Marcador no válido.")
	}
	if out.Label == "" {
		out.Label = "Marcador"
	}
	if len([]rune(out.Label)) > maxShortLen {
		return out, invalid("label", fmt.Sprintf("La etiqueta no puede superar los %d caracteres.", maxShortLen))
	}
	if len([]rune(out.Excerpt)) > maxExcerptLen {
		return out, invalid("excerpt", "El fragmento es demasiado largo.")
	}
	return out, nil
}

// ReaderChapter is a chapter prepared for the reading view.
type ReaderChapter struct {
	Chapter
	NovelTitle    string `json:"novelTitle"`
	PrevChapterID int64  `json:"prevChapterID"`
	NextChapterID int64  `json:"nextChapterID"`
}

// ResumePoint is the most recent reading position across the library.
type ResumePoint struct {
	Has          bool    `json:"has"`
	NovelID      int64   `json:"novelID"`
	ChapterID    int64   `json:"chapterID"`
	NovelTitle   string  `json:"novelTitle"`
	ChapterTitle string  `json:"chapterTitle"`
	Ratio        float64 `json:"ratio"`
	UpdatedAt    string  `json:"updatedAt"`
}

// ReaderSettings holds the typography preferences of the reading view.
type ReaderSettings struct {
	FontSize   int    `json:"fontSize"`
	FontFamily string `json:"fontFamily"`
	Width      string `json:"width"`
	LineHeight string `json:"lineHeight"`
}

// DefaultReaderSettings returns comfortable reading defaults.
func DefaultReaderSettings() ReaderSettings {
	return ReaderSettings{
		FontSize:   18,
		FontFamily: "serif",
		Width:      "normal",
		LineHeight: "normal",
	}
}

// Sanitize normalises reader settings, falling back to defaults when invalid.
func (s ReaderSettings) Sanitize() ReaderSettings {
	out := DefaultReaderSettings()
	if s.FontSize >= 13 && s.FontSize <= 30 {
		out.FontSize = s.FontSize
	}
	switch s.FontFamily {
	case "serif", "sans", "mono":
		out.FontFamily = s.FontFamily
	}
	switch s.Width {
	case "narrow", "normal", "wide":
		out.Width = s.Width
	}
	switch s.LineHeight {
	case "compact", "normal", "relaxed":
		out.LineHeight = s.LineHeight
	}
	return out
}

// AppSettings holds global interface preferences.
type AppSettings struct {
	Theme            string `json:"theme"`
	SidebarCollapsed bool   `json:"sidebarCollapsed"`
}

// DefaultAppSettings returns the default interface preferences.
func DefaultAppSettings() AppSettings {
	return AppSettings{Theme: "auto", SidebarCollapsed: false}
}

// Sanitize normalises app settings.
func (s AppSettings) Sanitize() AppSettings {
	out := s
	switch out.Theme {
	case "light", "dark", "auto":
	default:
		out.Theme = "auto"
	}
	return out
}

// AppInfo describes the local installation and its data.
type AppInfo struct {
	Version      string `json:"version"`
	DataPath     string `json:"dataPath"`
	DatabasePath string `json:"databasePath"`
	DatabaseSize int64  `json:"databaseSize"`
	Novels       int    `json:"novels"`
	Chapters     int    `json:"chapters"`
	TotalWords   int    `json:"totalWords"`
	BackupCount  int    `json:"backupCount"`
}

// BackupInfo describes a database backup file.
type BackupInfo struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
	CreatedAt string `json:"createdAt"`
}

// ExportResult reports the outcome of a project export.
type ExportResult struct {
	Cancelled bool   `json:"cancelled"`
	Path      string `json:"path"`
}

// ImportResult reports the outcome of a project import.
type ImportResult struct {
	Cancelled bool  `json:"cancelled"`
	Novel     Novel `json:"novel"`
}

// ProjectFile is the portable export format of a single novel.
type ProjectFile struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	ExportedAt string    `json:"exportedAt"`
	Novel      Novel     `json:"novel"`
	Chapters   []Chapter `json:"chapters"`
	Entities   []Entity  `json:"entities"`
	Cover      string    `json:"cover,omitempty"`
}

// Export format identifiers.
const (
	ProjectFormat  = "lorkhan-lexor-project"
	ProjectVersion = 1
)
