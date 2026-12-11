package services

import (
	"path/filepath"
	"strings"
	"testing"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/store"
)

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestSanitizeFilename(t *testing.T) {
	long := strings.Repeat("largo", 40) // 200 chars
	cases := []struct{ in, want string }{
		{"Mi novela", "Mi novela"},
		{"Carpeta/Título:final?", "Carpeta-Título-final-"},
		{"  ..  ", "novela"},
		{"", "novela"},
		{"...termina.en.punto", "termina.en.punto"},
		{long, long[:80]},
	}
	for _, tc := range cases {
		if got := sanitizeFilename(tc.in); got != tc.want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestAppSettingsRoundTrip(t *testing.T) {
	st := newTestStore(t)
	svc := NewSystemService(st)

	settings, err := svc.GetAppSettings()
	if err != nil {
		t.Fatalf("GetAppSettings: %v", err)
	}
	if settings.Theme != "auto" {
		t.Errorf("default theme = %q, want auto", settings.Theme)
	}

	settings.Theme = "dark"
	settings.SidebarCollapsed = true
	saved, err := svc.SetAppSettings(settings)
	if err != nil {
		t.Fatalf("SetAppSettings: %v", err)
	}
	if saved.Theme != "dark" || !saved.SidebarCollapsed {
		t.Fatalf("saved = %+v", saved)
	}

	again, err := svc.GetAppSettings()
	if err != nil || again != saved {
		t.Fatalf("reload = %+v, %v", again, err)
	}

	// Invalid themes fall back to the default.
	invalid, err := svc.SetAppSettings(models.AppSettings{Theme: "neón"})
	if err != nil || invalid.Theme != "auto" {
		t.Fatalf("invalid theme = %+v, %v", invalid, err)
	}
}

func TestReaderSettingsRoundTrip(t *testing.T) {
	st := newTestStore(t)
	svc := NewReaderService(st)

	settings, err := svc.GetReaderSettings()
	if err != nil {
		t.Fatalf("GetReaderSettings: %v", err)
	}
	if settings != models.DefaultReaderSettings() {
		t.Errorf("defaults = %+v", settings)
	}

	settings.FontSize = 22
	settings.FontFamily = "sans"
	settings.Width = "wide"
	settings.LineHeight = "relaxed"
	saved, err := svc.SetReaderSettings(settings)
	if err != nil {
		t.Fatalf("SetReaderSettings: %v", err)
	}
	again, err := svc.GetReaderSettings()
	if err != nil || again != saved {
		t.Fatalf("reload = %+v, %v", again, err)
	}

	// Out of range values are replaced by the defaults inside Sanitize.
	clamped, err := svc.SetReaderSettings(models.ReaderSettings{
		FontSize: 500, FontFamily: "Georgia", Width: "??", LineHeight: "x",
	})
	if err != nil {
		t.Fatalf("SetReaderSettings clamped: %v", err)
	}
	if clamped.FontSize != 18 || clamped.FontFamily != "serif" ||
		clamped.Width != "normal" || clamped.LineHeight != "normal" {
		t.Errorf("clamped = %+v, want defaults", clamped)
	}
}

func TestNovelServicePassThrough(t *testing.T) {
	st := newTestStore(t)
	novels := NewNovelService(st)

	created, err := novels.CreateNovel(models.NovelInput{Title: "Prueba"})
	if err != nil {
		t.Fatalf("CreateNovel: %v", err)
	}
	list, err := novels.ListNovels()
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("ListNovels = %+v, %v", list, err)
	}
	if list[0].ChapterCount != 1 {
		t.Errorf("ChapterCount = %d, want 1", list[0].ChapterCount)
	}

	// Empty results are empty slices, never nil, so the frontend can rely on
	// array methods.
	if err := novels.DeleteNovel(created.ID); err != nil {
		t.Fatalf("DeleteNovel: %v", err)
	}
	list, err = novels.ListNovels()
	if err != nil || list == nil || len(list) != 0 {
		t.Fatalf("empty ListNovels = %#v, %v", list, err)
	}
}

func TestCompleteCloseIsSafeWithoutApplication(t *testing.T) {
	st := newTestStore(t)
	svc := NewSystemService(st)
	// No Wails application exists in tests: CompleteClose must be a no-op.
	if err := svc.CompleteClose(); err != nil {
		t.Fatalf("CompleteClose: %v", err)
	}
}

func TestAgentsDisabledByDefault(t *testing.T) {
	st := newTestStore(t)
	svc := NewSystemService(st)

	info, err := svc.GetAgentsInfo()
	if err != nil {
		t.Fatalf("GetAgentsInfo: %v", err)
	}
	if info.Enabled {
		t.Error("la API de agentes debe estar desactivada por defecto")
	}

	on, err := svc.SetAgentsEnabled(true)
	if err != nil || !on.Enabled {
		t.Fatalf("SetAgentsEnabled(true) = %+v, %v", on, err)
	}
	off, err := svc.SetAgentsEnabled(false)
	if err != nil || off.Enabled {
		t.Fatalf("SetAgentsEnabled(false) = %+v, %v", off, err)
	}
}
