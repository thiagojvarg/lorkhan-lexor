// Package services exposes the application operations to the frontend through
// Wails service bindings. Every method returns values from the models package
// and produces user facing errors in Spanish.
package services

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
	"github.com/wailsapp/wails/v3/pkg/application"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/store"
)

const appName = "Lorkhan Lexor"

// EventCloseReady is emitted when the frontend confirmed that pending edits
// were flushed during a window close; main.go listens for it to release the
// real close.
const EventCloseReady = "app:close-ready"

// EventDatos is emitted after agent API writes so the GUI can refresh.
const EventDatos = "datos:actualizados"

// DataHome returns the per-user data directory of the application.
func DataHome() string { return filepath.Join(xdg.DataHome, appName) }

// DatabasePath returns the path of the SQLite database file.
func DatabasePath() string { return filepath.Join(DataHome(), "lexor.db") }

// BackupsDir returns the directory where manual backups are stored.
func BackupsDir() string { return filepath.Join(DataHome(), "backups") }

// ensureDirs creates the data and backup directories when missing.
func ensureDirs() error {
	for _, dir := range []string{DataHome(), BackupsDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("no se pudo crear el directorio de datos: %w", err)
		}
	}
	return nil
}

// AgentsControl starts and stops the embedded agent HTTP API.
type AgentsControl interface {
	Start() error
	Stop()
	Port() int
}

// AgentsInfo describes the agent API for the settings panel.
type AgentsInfo struct {
	Enabled   bool   `json:"enabled"`
	Port      int    `json:"port"`
	TokenPath string `json:"tokenPath"`
}

// SystemService exposes backup, export/import, settings and shutdown methods.
type SystemService struct {
	store *store.Store
}

// agentsCtrl is the API server toggled from settings. It is a package-level
// hook (not a service method) so Wails bindings never see the interface type.
var agentsCtrl AgentsControl

// SetAgentsControl wires the API server controlled from the settings panel.
func SetAgentsControl(c AgentsControl) { agentsCtrl = c }

// NewSystemService creates the service backed by st.
func NewSystemService(st *store.Store) *SystemService {
	return &SystemService{store: st}
}

// GetAgentsInfo reports the agent API state (disabled unless the user
// explicitly enabled it).
func (s *SystemService) GetAgentsInfo() (AgentsInfo, error) {
	raw, ok, err := s.store.GetSetting(settingAgents)
	if err != nil {
		return AgentsInfo{}, err
	}
	enabled := ok && raw == "1"
	info := AgentsInfo{Enabled: enabled, TokenPath: TokenPath()}
	if agentsCtrl != nil {
		info.Port = agentsCtrl.Port()
	}
	return info, nil
}

// SetAgentsEnabled stores the preference and starts or stops the API.
func (s *SystemService) SetAgentsEnabled(enabled bool) (AgentsInfo, error) {
	value := "0"
	if enabled {
		value = "1"
	}
	if err := s.store.SetSetting(settingAgents, value); err != nil {
		return AgentsInfo{}, err
	}
	if agentsCtrl != nil {
		if enabled {
			if err := agentsCtrl.Start(); err != nil {
				return AgentsInfo{}, fmt.Errorf("no se pudo iniciar la API local: %w", err)
			}
		} else {
			agentsCtrl.Stop()
		}
	}
	return s.GetAgentsInfo()
}

// TokenPath is where the local agent API token is stored (mode 0600).
func TokenPath() string { return filepath.Join(DataHome(), "api-token") }

// CompleteClose is called by the frontend once pending changes are flushed.
// It signals main.go, which releases the pending window close; when no close
// is pending the signal is simply ignored.
func (s *SystemService) CompleteClose() error {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventCloseReady, "close")
	}
	return nil
}

// ServiceShutdown closes the database when the application exits.
func (s *SystemService) ServiceShutdown() error {
	return s.store.Close()
}

// GetAppInfo returns version and storage information for the settings panel.
func (s *SystemService) GetAppInfo() (models.AppInfo, error) {
	if err := ensureDirs(); err != nil {
		return models.AppInfo{}, err
	}
	novels, chapters, words, err := s.store.LibraryCounts()
	if err != nil {
		return models.AppInfo{}, err
	}
	backups, err := s.store.ListBackups(BackupsDir())
	if err != nil {
		return models.AppInfo{}, err
	}
	return models.AppInfo{
		Version:      "1.1.11",
		DataPath:     DataHome(),
		DatabasePath: s.store.DatabasePath(),
		DatabaseSize: s.store.DatabaseSize(),
		Novels:       novels,
		Chapters:     chapters,
		TotalWords:   words,
		BackupCount:  len(backups),
	}, nil
}

// CreateBackup snapshots the database into the backups directory.
func (s *SystemService) CreateBackup() (models.BackupInfo, error) {
	if err := ensureDirs(); err != nil {
		return models.BackupInfo{}, err
	}
	return s.store.CreateBackup(BackupsDir())
}

// ListBackups returns the available manual backups, newest first.
func (s *SystemService) ListBackups() ([]models.BackupInfo, error) {
	if err := ensureDirs(); err != nil {
		return nil, err
	}
	backups, err := s.store.ListBackups(BackupsDir())
	if err != nil {
		return nil, err
	}
	if backups == nil {
		backups = []models.BackupInfo{}
	}
	return backups, nil
}

// DeleteBackup removes the named backup file.
func (s *SystemService) DeleteBackup(name string) error {
	return s.store.DeleteBackup(BackupsDir(), name)
}

// RestoreBackup replaces the database with the named backup after verifying
// it. The previous state is preserved as an extra backup first.
func (s *SystemService) RestoreBackup(name string) error {
	return s.store.RestoreBackup(BackupsDir(), name)
}

// GetAppSettings returns the stored UI settings, or the defaults.
func (s *SystemService) GetAppSettings() (models.AppSettings, error) {
	settings := models.AppSettings{}
	_, err := loadSetting(s.store, settingApp, &settings)
	if err != nil {
		return models.AppSettings{}, err
	}
	return settings.Sanitize(), nil
}

// SetAppSettings validates and stores the UI settings.
func (s *SystemService) SetAppSettings(in models.AppSettings) (models.AppSettings, error) {
	sanitized := in.Sanitize()
	if err := saveSetting(s.store, settingApp, sanitized); err != nil {
		return models.AppSettings{}, err
	}
	return sanitized, nil
}
