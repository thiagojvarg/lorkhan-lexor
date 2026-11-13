package store

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"sort"
	"time"

	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/textutil"
)

// MaxProjectBytes limits the size of an importable project file.
const MaxProjectBytes = 64 << 20 // 64 MiB

// ExportProject serialises a novel with its chapters and story bible into the
// portable project format. The cover, when present, is embedded as base64.
func (s *Store) ExportProject(novelID int64) ([]byte, error) {
	novel, err := s.GetNovel(novelID)
	if err != nil {
		return nil, err
	}
	chapters, err := s.ListChapters(novelID)
	if err != nil {
		return nil, err
	}
	// ListChapters omits the content on purpose: load it for every chapter.
	for i := range chapters {
		full, err := s.GetChapter(chapters[i].ID)
		if err != nil {
			return nil, err
		}
		chapters[i] = full
	}
	entities, err := s.ListEntities(novelID, "")
	if err != nil {
		return nil, err
	}
	if entities == nil {
		entities = []models.Entity{}
	}
	if chapters == nil {
		chapters = []models.Chapter{}
	}

	project := models.ProjectFile{
		Format:     models.ProjectFormat,
		Version:    models.ProjectVersion,
		ExportedAt: time.Now().Format(time.RFC3339),
		Novel:      novel,
		Chapters:   chapters,
		Entities:   entities,
	}
	if cover, ok, err := s.GetCover(novelID); err == nil && ok {
		project.Cover = base64.StdEncoding.EncodeToString(cover)
	}

	data, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("no se pudo serializar el proyecto: %w", err)
	}
	return data, nil
}

// ImportProject validates a portable project file and inserts it as a new
// novel, never overwriting existing data.
func (s *Store) ImportProject(data []byte) (models.Novel, error) {
	if len(data) == 0 {
		return models.Novel{}, fmt.Errorf("el archivo está vacío")
	}
	if len(data) > MaxProjectBytes {
		return models.Novel{}, fmt.Errorf("el archivo supera el tamaño máximo permitido")
	}

	var project models.ProjectFile
	if err := json.Unmarshal(data, &project); err != nil {
		return models.Novel{}, fmt.Errorf("el archivo no es un proyecto de Lorkhan Lexor válido")
	}
	if project.Format != models.ProjectFormat {
		return models.Novel{}, fmt.Errorf("el archivo no pertenece al formato de Lorkhan Lexor")
	}
	if project.Version < 1 || project.Version > models.ProjectVersion {
		return models.Novel{}, fmt.Errorf("el proyecto usa una versión no soportada (%d)", project.Version)
	}

	input := models.NovelInput{
		Title:    project.Novel.Title,
		Author:   project.Novel.Author,
		Genre:    project.Novel.Genre,
		Synopsis: project.Novel.Synopsis,
		Status:   project.Novel.Status,
	}
	sanitized, err := models.SanitizeNovelInput(input)
	if err != nil {
		return models.Novel{}, fmt.Errorf("la novela del proyecto no es válida: %w", err)
	}

	var cover []byte
	if project.Cover != "" {
		cover, err = base64.StdEncoding.DecodeString(project.Cover)
		if err != nil {
			return models.Novel{}, fmt.Errorf("la portada del proyecto está dañada")
		}
		if err := validateCover(cover); err != nil {
			return models.Novel{}, fmt.Errorf("la portada del proyecto no es válida: %w", err)
		}
	}

	// Order chapters by their recorded position and keep only well formed ones.
	chapters := append([]models.Chapter(nil), project.Chapters...)
	sort.SliceStable(chapters, func(i, j int) bool { return chapters[i].Position < chapters[j].Position })
	if len(chapters) > maxImportChapters {
		return models.Novel{}, fmt.Errorf("el proyecto tiene demasiados capítulos")
	}

	db := s.database()
	tx, err := db.Begin()
	if err != nil {
		return models.Novel{}, err
	}
	defer func() { _ = tx.Rollback() }()

	ts := now()
	res, err := tx.Exec(`
		INSERT INTO novels (title, author, genre, synopsis, status, cover, word_count, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?)`,
		sanitized.Title, sanitized.Author, sanitized.Genre, sanitized.Synopsis, sanitized.Status, nullableBytes(cover), ts, ts)
	if err != nil {
		return models.Novel{}, fmt.Errorf("no se pudo importar la novela: %w", err)
	}
	novelID, err := res.LastInsertId()
	if err != nil {
		return models.Novel{}, err
	}

	if len(chapters) == 0 {
		if _, err := tx.Exec(`
			INSERT INTO chapters (novel_id, title, position, content, words, created_at, updated_at)
			VALUES (?, 'Capítulo 1', 0, '', 0, ?, ?)`, novelID, ts, ts); err != nil {
			return models.Novel{}, err
		}
	}
	for pos, ch := range chapters {
		title := sanitizeChapterTitle(ch.Title)
		content := ch.Content
		if len(content) > models.MaxContentBytes {
			return models.Novel{}, fmt.Errorf("el capítulo %d supera el tamaño máximo permitido", pos+1)
		}
		if _, err := tx.Exec(`
			INSERT INTO chapters (novel_id, title, position, content, words, created_at, updated_at)
			VALUES (?, ?, ?, ?, 0, ?, ?)`, novelID, title, pos, content, ts, ts); err != nil {
			return models.Novel{}, fmt.Errorf("no se pudo importar un capítulo: %w", err)
		}
	}

	seen := make(map[string]bool, len(project.Entities))
	position := 0
	for _, entity := range project.Entities {
		in := models.EntityInput{
			NovelID:     novelID,
			Kind:        entity.Kind,
			Name:        entity.Name,
			Role:        entity.Role,
			Description: entity.Description,
		}
		sanitizedEntity, err := models.SanitizeEntityInput(in)
		if err != nil {
			continue // Skip malformed entries instead of failing the import.
		}
		key := sanitizedEntity.Kind + "\x00" + sanitizedEntity.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := tx.Exec(`
			INSERT INTO entities (novel_id, kind, name, role, description, position, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			novelID, sanitizedEntity.Kind, sanitizedEntity.Name, sanitizedEntity.Role,
			sanitizedEntity.Description, position, ts, ts); err != nil {
			return models.Novel{}, fmt.Errorf("no se pudo importar una ficha: %w", err)
		}
		position++
	}

	if err := tx.Commit(); err != nil {
		return models.Novel{}, err
	}

	// Recompute the word counter from the imported content.
	if err := s.recomputeWordCount(novelID); err != nil {
		return models.Novel{}, err
	}
	return s.GetNovel(novelID)
}

const maxImportChapters = 2000

func nullableBytes(data []byte) any {
	if len(data) == 0 {
		return nil
	}
	return data
}

// recomputeWordCount recalculates novels.word_count from its chapters.
func (s *Store) recomputeWordCount(novelID int64) error {
	db := s.database()
	var total int
	rows, err := db.Query(`SELECT content FROM chapters WHERE novel_id = ?`, novelID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			rows.Close()
			return err
		}
		words, _, _ := textutil.Stats(content)
		total += words
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec(`UPDATE novels SET word_count = ? WHERE id = ?`, total, novelID)
	return err
}

// validateCover ensures the bytes are a decodable image within size bounds.
func validateCover(data []byte) error {
	if len(data) == 0 {
		return errors.New("imagen vacía")
	}
	if len(data) > 8<<20 {
		return errors.New("la imagen supera los 8 MB")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return errors.New("el archivo no es una imagen JPEG, PNG o GIF válida")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8000 || cfg.Height > 8000 {
		return errors.New("las dimensiones de la imagen no son válidas")
	}
	return nil
}

// ValidateCover is the exported validation used by the services layer.
func ValidateCover(data []byte) error { return validateCover(data) }

// WriteProjectFile writes export data to path, refusing to silently replace an
// existing file unless overwrite is true.
func WriteProjectFile(path string, data []byte, overwrite bool) error {
	if path == "" {
		return errors.New("ruta no especificada")
	}
	if !overwrite {
		if _, err := os.Stat(path); err == nil {
			return errors.New("ya existe un archivo en esa ruta")
		}
	}
	tmp := path + ".exporting"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("no se pudo escribir el archivo: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("no se pudo guardar el archivo: %w", err)
	}
	return nil
}

// ReadProjectFile loads and caps a project file from disk.
func ReadProjectFile(path string) ([]byte, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el archivo: %w", err)
	}
	if stat.Size() > MaxProjectBytes {
		return nil, fmt.Errorf("el archivo supera el tamaño máximo permitido")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("no se pudo leer el archivo: %w", err)
	}
	return data, nil
}
