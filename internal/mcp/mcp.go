// Package mcp runs a stdio Model Context Protocol server so agents can call
// Lorkhan Lexor tools directly. It is a thin client of the localhost API:
// run with `lorkhanlexor mcp` while the app is open.
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"lorkhanlexor/internal/api"
	"lorkhanlexor/internal/services"
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type server struct {
	base  string
	token string
	http  *http.Client
}

// Run serves MCP over stdin/stdout until EOF.
func Run() error {
	raw, err := os.ReadFile(services.TokenPath())
	if err != nil {
		return fmt.Errorf("no encuentro api-token: abre Lorkhan Lexor una vez para generarlo (%w)", err)
	}
	s := &server{
		base:  fmt.Sprintf("http://127.0.0.1:%d", api.PortFromEnv()),
		token: strings.TrimSpace(string(raw)),
		http:  &http.Client{Timeout: 15 * time.Second},
	}
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1<<20), 8<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			s.write(response{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "JSON inválido"}})
			continue
		}
		if resp := s.handle(req); resp != nil {
			s.write(*resp)
		}
	}
	return sc.Err()
}

func (s *server) write(resp response) {
	out, err := json.Marshal(resp)
	if err != nil {
		return
	}
	fmt.Println(string(out))
}

func (s *server) handle(req request) *response {
	ok := func(result any) *response {
		return &response{JSONRPC: "2.0", ID: req.ID, Result: result}
	}
	fail := func(code int, msg string) *response {
		return &response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: code, Message: msg}}
	}
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		if params.ProtocolVersion == "" {
			params.ProtocolVersion = "2024-11-05"
		}
		return ok(map[string]any{
			"protocolVersion": params.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "lorkhan-lexor", "version": "1.1.11"},
		})
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		return ok(map[string]any{"tools": tools()})
	case "tools/call":
		return s.callTool(req)
	default:
		return fail(-32601, "Método no disponible: "+req.Method)
	}
}

func (s *server) callTool(req request) *response {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		return &response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "Parámetros inválidos"}}
	}
	args := map[string]any{}
	if len(params.Arguments) > 0 {
		_ = json.Unmarshal(params.Arguments, &args)
	}
	body, err := s.dispatch(params.Name, args)
	if err != nil {
		return okText(req.ID, err.Error(), true)
	}
	return okText(req.ID, body, false)
}

func okText(id json.RawMessage, text string, isError bool) *response {
	return &response{JSONRPC: "2.0", ID: id, Result: map[string]any{
		"content": []map[string]any{{"type": "text", "text": text}},
		"isError": isError,
	}}
}

// dispatch maps a tool call onto the HTTP API and returns the raw JSON body.
func (s *server) dispatch(name string, args map[string]any) (string, error) {
	switch name {
	case "estado":
		return s.do(http.MethodGet, "/v1/estado", nil)
	case "listar_novelas":
		return s.do(http.MethodGet, "/v1/novelas", nil)
	case "crear_novela":
		return s.do(http.MethodPost, "/v1/novelas", args)
	case "obtener_novela":
		id, err := intArgAny(args, "id", "novel_id")
		if err != nil {
			return "", err
		}
		return s.do(http.MethodGet, fmt.Sprintf("/v1/novelas/%d", id), nil)
	case "obtener_capitulo":
		id, err := intArgAny(args, "id", "chapter_id")
		if err != nil {
			return "", err
		}
		return s.do(http.MethodGet, fmt.Sprintf("/v1/capitulos/%d", id), nil)
	case "escribir_capitulo":
		return s.writeChapter(args)
	case "agregar_texto":
		id, err := intArg(args, "chapter_id")
		if err != nil {
			return "", err
		}
		text, _ := args["text"].(string)
		if strings.TrimSpace(text) == "" {
			return "", fmt.Errorf("falta text")
		}
		return s.do(http.MethodPost, fmt.Sprintf("/v1/capitulos/%d/texto", id), map[string]any{"text": text})
	default:
		return "", fmt.Errorf("tool desconocida: %s", name)
	}
}

// escribir_capitulo crea un capítulo (novel_id) o reemplaza uno existente
// (chapter_id). Exige exactamente uno de los dos: enviar ambos podría
// sobrescribir un capítulo sin querer.
func (s *server) writeChapter(args map[string]any) (string, error) {
	hasChapter := hasArg(args, "chapter_id")
	hasNovel := hasArg(args, "novel_id")
	if hasChapter && hasNovel {
		return "", fmt.Errorf("indica novel_id (crear) o chapter_id (reemplazar), no ambos")
	}
	if hasChapter {
		chID, err := toInt(args["chapter_id"])
		if err != nil {
			return "", fmt.Errorf("chapter_id inválido: %w", err)
		}
		return s.do(http.MethodPut, fmt.Sprintf("/v1/capitulos/%d", chID), args)
	}
	if hasNovel {
		novID, err := toInt(args["novel_id"])
		if err != nil {
			return "", fmt.Errorf("novel_id inválido: %w", err)
		}
		return s.do(http.MethodPost, fmt.Sprintf("/v1/novelas/%d/capitulos", novID), args)
	}
	return "", fmt.Errorf("indica novel_id (crear) o chapter_id (reemplazar)")
}

func (s *server) do(method, path string, body any) (string, error) {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return "", err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.base+path, rdr)
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Lexor-Token", s.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("la app no está corriendo o la API está apagada (Ajustes → Agentes): %v", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error != "" {
			return "", fmt.Errorf("%s", e.Error)
		}
		return "", fmt.Errorf("error HTTP %d", resp.StatusCode)
	}
	return string(raw), nil
}

func intArg(args map[string]any, key string) (int64, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return 0, fmt.Errorf("falta %s", key)
	}
	return toInt(v)
}

// hasArg reports whether the argument is present and not null.
func hasArg(args map[string]any, key string) bool {
	v, ok := args[key]
	return ok && v != nil
}

// intArgAny acepta varias nombres de argumento (p. ej. id o chapter_id).
func intArgAny(args map[string]any, keys ...string) (int64, error) {
	for _, k := range keys {
		if v, ok := args[k]; ok && v != nil {
			return toInt(v)
		}
	}
	return 0, fmt.Errorf("falta %s", keys[0])
}

// toInt converts an argument into a positive integer id. Fractional numbers
// (e.g. 1.9) are rejected instead of being silently truncated.
func toInt(v any) (int64, error) {
	var id int64
	switch n := v.(type) {
	case float64:
		if n != math.Trunc(n) || n < 1 || n >= 1<<63 {
			return 0, fmt.Errorf("debe ser un entero")
		}
		id = int64(n)
	case int64:
		id = n
	case int:
		id = int64(n)
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("debe ser un entero")
		}
		id = parsed
	default:
		return 0, fmt.Errorf("número inválido")
	}
	if id <= 0 {
		return 0, fmt.Errorf("debe ser un entero positivo")
	}
	return id, nil
}

// tools declares the agent-facing surface. Keep descriptions short: every
// token counts for the caller.
func tools() []tool {
	mk := func(name, desc, schema string) tool {
		return tool{Name: name, Description: desc, InputSchema: json.RawMessage(schema)}
	}
	return []tool{
		mk("estado", "Recuentos globales: novelas, capítulos, palabras.", `{"type":"object","properties":{}}`),
		mk("listar_novelas", "Novelas con id, título, palabras y capítulos.", `{"type":"object","properties":{}}`),
		mk("crear_novela", "Crea una novela. Requiere title.", `{"type":"object","properties":{"title":{"type":"string"},"author":{"type":"string"},"genre":{"type":"string"},"synopsis":{"type":"string"},"status":{"type":"string"}},"required":["title"]}`),
		mk("obtener_novela", "Datos de una novela y su lista de capítulos (id, título, palabras).", `{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}`),
		mk("obtener_capitulo", "Lee un capítulo: text (texto plano) y html.", `{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}`),
		mk("escribir_capitulo", "Crea o reemplaza un capítulo. Indica exactamente uno: novel_id (crear) o chapter_id (reemplazar), junto con content (title opcional). format: text|html (por defecto text).", `{"type":"object","properties":{"novel_id":{"type":"integer"},"chapter_id":{"type":"integer"},"title":{"type":"string"},"content":{"type":"string"},"format":{"type":"string","enum":["text","html"]}},"required":["content"],"oneOf":[{"required":["novel_id"]},{"required":["chapter_id"]}]}`),
		mk("agregar_texto", "Añade texto al final de un capítulo (text).", `{"type":"object","properties":{"chapter_id":{"type":"integer"},"text":{"type":"string"}},"required":["chapter_id","text"]}`),
	}
}
