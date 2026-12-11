package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/services"
	"lorkhanlexor/internal/store"
)

// TestMain points XDG_DATA_HOME at a temporary directory so tests never read
// or write the real user data (database, api-token).
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lexor-api-test")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = os.Setenv("XDG_DATA_HOME", dir)
	xdg.Reload()
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func newTestServer(t *testing.T) (*Server, *store.Store, *httptest.Server) {
	t.Helper()
	st := newTestStore(t)
	s, err := NewServer(st, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(s.handler)
	t.Cleanup(ts.Close)
	return s, st, ts
}

func doReq(t *testing.T, ts *httptest.Server, method, path, token, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if token != "" {
		req.Header.Set("X-Lexor-Token", token)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestAuthRequired(t *testing.T) {
	s, _, ts := newTestServer(t)

	cases := []struct {
		name  string
		token string
		want  int
	}{
		{"sin token", "", http.StatusUnauthorized},
		{"token equivocado", "0000000000000000000000000000000000000000000000000000", http.StatusUnauthorized},
		{"token válido", s.token, http.StatusOK},
	}
	for _, tc := range cases {
		resp := doReq(t, ts, http.MethodGet, "/v1/estado", tc.token, "")
		if resp.StatusCode != tc.want {
			t.Errorf("%s: status = %d, want %d", tc.name, resp.StatusCode, tc.want)
		}
	}
}

func TestCreateChapterWithContent(t *testing.T) {
	s, st, ts := newTestServer(t)

	novel, err := services.NewNovelService(st).CreateNovel(models.NovelInput{Title: "Prueba"})
	if err != nil {
		t.Fatalf("CreateNovel: %v", err)
	}
	resp := doReq(t, ts, http.MethodPost, fmt.Sprintf("/v1/novelas/%d/capitulos", novel.ID), s.token,
		`{"title":"Uno","content":"Hola mundo"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	var created map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if created["text"] != "Hola mundo" {
		t.Errorf("text = %v, want Hola mundo", created["text"])
	}
	chapters, err := s.novels.ListChapters(novel.ID)
	if err != nil {
		t.Fatalf("ListChapters: %v", err)
	}
	if len(chapters) != 2 {
		t.Errorf("capítulos = %d, want 2 (el inicial + el creado)", len(chapters))
	}
}

// Regression: a chapter whose content exceeds the limit must be rejected
// BEFORE it is created, so a failed request never leaves an empty orphan.
func TestCreateChapterRejectsOversizedContent(t *testing.T) {
	s, st, ts := newTestServer(t)

	novel, err := services.NewNovelService(st).CreateNovel(models.NovelInput{Title: "Prueba"})
	if err != nil {
		t.Fatalf("CreateNovel: %v", err)
	}
	before, err := s.novels.ListChapters(novel.ID)
	if err != nil {
		t.Fatalf("ListChapters: %v", err)
	}

	huge := strings.Repeat("a", models.MaxContentBytes+1)
	resp := doReq(t, ts, http.MethodPost, fmt.Sprintf("/v1/novelas/%d/capitulos", novel.ID), s.token,
		`{"title":"Grande","content":"`+huge+`"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}

	after, err := s.novels.ListChapters(novel.ID)
	if err != nil {
		t.Fatalf("ListChapters: %v", err)
	}
	if len(after) != len(before) {
		t.Errorf("la operación fallida dejó capítulos: %d → %d", len(before), len(after))
	}
}

func TestAppendTextValidation(t *testing.T) {
	s, st, ts := newTestServer(t)

	novel, err := services.NewNovelService(st).CreateNovel(models.NovelInput{Title: "Prueba"})
	if err != nil {
		t.Fatalf("CreateNovel: %v", err)
	}
	chapters, err := s.novels.ListChapters(novel.ID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("ListChapters: %v, %v", chapters, err)
	}
	id := chapters[0].ID

	if resp := doReq(t, ts, http.MethodPost, fmt.Sprintf("/v1/capitulos/%d/texto", id), s.token, `{"text":"  "}`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("texto vacío: status = %d, want 400", resp.StatusCode)
	}
	if resp := doReq(t, ts, http.MethodPost, fmt.Sprintf("/v1/capitulos/%d/texto", id), s.token, `{"text":"hola"}`); resp.StatusCode != http.StatusOK {
		t.Errorf("texto válido: status = %d, want 200", resp.StatusCode)
	}
	if resp := doReq(t, ts, http.MethodPost, fmt.Sprintf("/v1/capitulos/%d/texto", id), "", `{"text":"hola"}`); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("sin token: status = %d, want 401", resp.StatusCode)
	}
}

func TestListensOnLoopbackOnly(t *testing.T) {
	st := newTestStore(t)
	s, err := NewServer(st, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	s.port = 0 // random free port
	if err := s.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer s.Stop()

	addr, ok := s.ln.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("Addr = %v, want *net.TCPAddr", s.ln.Addr())
	}
	if !addr.IP.IsLoopback() {
		t.Errorf("la API escucha en %s; solo debe escuchar en 127.0.0.1", addr)
	}
}
