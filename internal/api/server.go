// Package api exposes a localhost-only HTTP API so AI agents can read and
// write novels and chapters without driving the GUI. It reuses the same
// service layer as the interface, so agent writes appear in the app.
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lorkhanlexor/internal/models"
	"lorkhanlexor/internal/services"
	"lorkhanlexor/internal/store"
)

// DefaultPort is the fixed local port of the agent API (override: LEXOR_API_PORT).
const DefaultPort = 47321

// PortFromEnv resolves the configured port.
func PortFromEnv() int {
	if v := strings.TrimSpace(os.Getenv("LEXOR_API_PORT")); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return DefaultPort
}

// TokenPath is where the local access token lives (0600).
func TokenPath() string { return services.TokenPath() }

// Server is the embedded agent API. It implements Start/Stop so the system
// service can toggle it from the settings panel.
type Server struct {
	srv     *http.Server
	handler http.Handler
	novels  *services.NovelService
	reader  *services.ReaderService
	token   string
	emit    func(kind string)
	port    int
	ln      net.Listener
}

// NewServer builds the API around the shared store. emit is called after
// successful writes ("novela" or "capitulo") so the GUI can refresh.
func NewServer(st *store.Store, emit func(kind string)) (*Server, error) {
	token, err := loadOrCreateToken()
	if err != nil {
		return nil, err
	}
	s := &Server{
		novels: services.NewNovelService(st),
		reader: services.NewReaderService(st),
		token:  token,
		emit:   emit,
		port:   PortFromEnv(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/estado", s.auth(s.handleEstado))
	mux.HandleFunc("GET /v1/novelas", s.auth(s.handleListNovels))
	mux.HandleFunc("POST /v1/novelas", s.auth(s.handleCreateNovel))
	mux.HandleFunc("GET /v1/novelas/{id}", s.auth(s.handleGetNovel))
	mux.HandleFunc("POST /v1/novelas/{id}/capitulos", s.auth(s.handleCreateChapter))
	mux.HandleFunc("GET /v1/capitulos/{id}", s.auth(s.handleGetChapter))
	mux.HandleFunc("PUT /v1/capitulos/{id}", s.auth(s.handleUpdateChapter))
	mux.HandleFunc("POST /v1/capitulos/{id}/texto", s.auth(s.handleAppendText))
	s.handler = mux
	return s, nil
}

// Start listens on 127.0.0.1 at the configured port.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", s.port))
	if err != nil {
		return err
	}
	s.ln = ln
	s.srv = &http.Server{Handler: s.handler, ReadHeaderTimeout: 5 * time.Second}
	srv := s.srv
	go func() { _ = srv.Serve(ln) }()
	return nil
}

// Stop shuts the server down; safe to call when not running.
func (s *Server) Stop() {
	if s.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
	s.srv = nil
}

// Port returns the bound port (0 when not running).
func (s *Server) Port() int { return s.port }

// --- auth ---

func loadOrCreateToken() (string, error) {
	path := TokenPath()
	if raw, err := os.ReadFile(path); err == nil {
		if tok := strings.TrimSpace(string(raw)); tok != "" {
			return tok, nil
		}
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(buf)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, []byte(tok+"\n"), 0o600); err != nil {
		return "", err
	}
	return tok, nil
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Lexor-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			writeErr(w, http.StatusUnauthorized, "Token inválido. Usa X-Lexor-Token con el valor de api-token.")
			return
		}
		next(w, r)
	}
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decode(r *http.Request, v any) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

var (
	brRe    = regexp.MustCompile(`(?i)<br\s*/?>`)
	endRe   = regexp.MustCompile(`(?i)</(div|p|h[1-6]|li|blockquote|tr|figure)>`)
	tagRe   = regexp.MustCompile(`<[^>]*>`)
	spaceRe = regexp.MustCompile(`\n{3,}`)
)

// TextToHTML converts plain text into the editor's block format: one <div>
// per line, blank lines become <div><br></div>.
func TextToHTML(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var b strings.Builder
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			b.WriteString("<div><br></div>")
		} else {
			b.WriteString("<div>")
			b.WriteString(html.EscapeString(line))
			b.WriteString("</div>")
		}
	}
	return b.String()
}

// HTMLToText strips markup into readable plain text for agents.
func HTMLToText(s string) string {
	s = endRe.ReplaceAllString(s, "\n")
	s = brRe.ReplaceAllString(s, "\n")
	s = tagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = spaceRe.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}

// convertContent renders incoming content as stored HTML. format "html"
// keeps the markup as-is; anything else (default) treats it as plain text.
func convertContent(content, format string) string {
	if strings.EqualFold(format, "html") {
		return content
	}
	return TextToHTML(content)
}

func pathID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

// --- handlers ---

func (s *Server) handleEstado(w http.ResponseWriter, _ *http.Request) {
	stats, err := s.reader.LibraryStats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app":     "Lorkhan Lexor",
		"version": "1.1.11",
		"novels":  stats.Novels,
		"chapters": stats.Chapters,
		"words":   stats.Words,
		"port":    s.port,
	})
}

func (s *Server) handleListNovels(w http.ResponseWriter, _ *http.Request) {
	novels, err := s.novels.ListNovels()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, novels)
}

func (s *Server) handleCreateNovel(w http.ResponseWriter, r *http.Request) {
	var in models.NovelInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}
	novel, err := s.novels.CreateNovel(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.emit != nil {
		s.emit("novela")
	}
	writeJSON(w, http.StatusCreated, novel)
}

func (s *Server) handleGetNovel(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Id inválido.")
		return
	}
	novel, err := s.novels.GetNovel(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	chapters, err := s.novels.ListChapters(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type chap struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Position int    `json:"position"`
		Words    int    `json:"words"`
	}
	list := make([]chap, 0, len(chapters))
	for _, c := range chapters {
		list = append(list, chap{ID: c.ID, Title: c.Title, Position: c.Position, Words: c.Words})
	}
	writeJSON(w, http.StatusOK, map[string]any{"novel": novel, "chapters": list})
}

func (s *Server) handleCreateChapter(w http.ResponseWriter, r *http.Request) {
	novelID, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Id inválido.")
		return
	}
	var in struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Format  string `json:"format"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Capítulo sin título"
	}
	content := ""
	if strings.TrimSpace(in.Content) != "" {
		content = convertContent(in.Content, in.Format)
	}
	// Validated before creating the chapter so a rejected save can never
	// leave an empty orphan behind.
	if len(content) > models.MaxContentBytes {
		writeErr(w, http.StatusBadRequest, "El capítulo supera el tamaño máximo permitido.")
		return
	}
	chapter, err := s.novels.CreateChapter(novelID, title)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if content != "" {
		updated, err := s.novels.UpdateChapter(chapter.ID, chapter.Title, content)
		if err != nil {
			_ = s.novels.DeleteChapter(chapter.ID)
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		chapter = updated
	}
	if s.emit != nil {
		s.emit("capitulo")
	}
	writeJSON(w, http.StatusCreated, chapterView(chapter))
}

func (s *Server) handleGetChapter(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Id inválido.")
		return
	}
	chapter, err := s.novels.GetChapter(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, chapterView(chapter))
}

func (s *Server) handleUpdateChapter(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Id inválido.")
		return
	}
	var in struct {
		Title   *string `json:"title"`
		Content *string `json:"content"`
		Format  string  `json:"format"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}
	if in.Content == nil {
		writeErr(w, http.StatusBadRequest, "El contenido es obligatorio para actualizar un capítulo.")
		return
	}
	current, err := s.novels.GetChapter(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	title := current.Title
	if in.Title != nil {
		if t := strings.TrimSpace(*in.Title); t != "" {
			title = t
		}
	}
	chapter, err := s.novels.UpdateChapter(id, title, convertContent(*in.Content, in.Format))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.emit != nil {
		s.emit("capitulo")
	}
	writeJSON(w, http.StatusOK, chapterView(chapter))
}

func (s *Server) handleAppendText(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Id inválido.")
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}
	if strings.TrimSpace(in.Text) == "" {
		writeErr(w, http.StatusBadRequest, "El texto no puede estar vacío.")
		return
	}
	current, err := s.novels.GetChapter(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	content := current.Content + TextToHTML(in.Text)
	chapter, err := s.novels.UpdateChapter(id, current.Title, content)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.emit != nil {
		s.emit("capitulo")
	}
	writeJSON(w, http.StatusOK, chapterView(chapter))
}

// chapterView returns the agent-friendly shape: plain text plus raw HTML.
func chapterView(c models.Chapter) map[string]any {
	return map[string]any{
		"id":        c.ID,
		"novelID":   c.NovelID,
		"title":     c.Title,
		"position":  c.Position,
		"words":     c.Words,
		"text":      HTMLToText(c.Content),
		"html":      c.Content,
		"updatedAt": c.UpdatedAt,
	}
}
