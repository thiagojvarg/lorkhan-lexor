package services

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/store"
)

// ExportNovel opens a save dialog and writes the portable project file for
// the given novel. A cancelled dialog returns Cancelled without an error.
func (s *SystemService) ExportNovel(novelID int64) (models.ExportResult, error) {
	novel, err := s.store.GetNovel(novelID)
	if err != nil {
		return models.ExportResult{}, err
	}
	data, err := s.store.ExportProject(novelID)
	if err != nil {
		return models.ExportResult{}, err
	}

	app := application.Get()
	if app == nil {
		return models.ExportResult{}, fmt.Errorf("los diálogos no están disponibles")
	}
	path, err := app.Dialog.SaveFile().
		AttachToWindow(app.Window.Current()).
		AddFilter("Proyecto de Lorkhan Lexor", "*.json").
		SetDirectory(xdgDocumentsOrHome()).
		SetFilename(sanitizeFilename(novel.Title) + ".lhx.json").
		SetMessage("Exporta la novela con sus capítulos y fichas como un archivo portátil.").
		PromptForSingleSelection()
	if err != nil {
		return models.ExportResult{}, fmt.Errorf("no se pudo abrir el diálogo de exportación: %w", err)
	}
	if path == "" {
		return models.ExportResult{Cancelled: true}, nil
	}
	if err := store.WriteProjectFile(path, data, true); err != nil {
		return models.ExportResult{}, err
	}
	return models.ExportResult{Path: path}, nil
}

// ImportNovel opens a file dialog, validates the project file and inserts it
// as a new novel. A cancelled dialog returns Cancelled without an error.
func (s *SystemService) ImportNovel() (models.ImportResult, error) {
	app := application.Get()
	if app == nil {
		return models.ImportResult{}, fmt.Errorf("los diálogos no están disponibles")
	}
	path, err := app.Dialog.OpenFile().
		AttachToWindow(app.Window.Current()).
		CanChooseFiles(true).
		AddFilter("Proyecto de Lorkhan Lexor", "*.json").
		SetTitle("Importar proyecto de Lorkhan Lexor").
		SetDirectory(xdgDocumentsOrHome()).
		PromptForSingleSelection()
	if err != nil {
		return models.ImportResult{}, fmt.Errorf("no se pudo abrir el diálogo de importación: %w", err)
	}
	if path == "" {
		return models.ImportResult{Cancelled: true}, nil
	}
	data, err := store.ReadProjectFile(path)
	if err != nil {
		return models.ImportResult{}, err
	}
	novel, err := s.store.ImportProject(data)
	if err != nil {
		return models.ImportResult{}, err
	}
	return models.ImportResult{Novel: novel}, nil
}

// xdgDocumentsOrHome prefers the user documents folder for file dialogs.
func xdgDocumentsOrHome() string {
	dir := userDocumentsDir()
	if dir == "" {
		return ""
	}
	return dir
}

// userDocumentsDir resolves the documents directory, falling back to the
// user home directory.
func userDocumentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	documents := filepath.Join(home, "Documents")
	if info, err := os.Stat(documents); err == nil && info.IsDir() {
		return documents
	}
	return home
}
