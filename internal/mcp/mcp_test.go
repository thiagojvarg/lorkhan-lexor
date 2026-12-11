package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestToInt(t *testing.T) {
	cases := []struct {
		in   any
		want int64
		ok   bool
	}{
		{float64(7), 7, true},
		{int64(5), 5, true},
		{int(3), 3, true},
		{"42", 42, true},
		{" 42 ", 42, true},
		{float64(1.9), 0, false},
		{"1.9", 0, false},
		{"abc", 0, false},
		{float64(0), 0, false},
		{float64(-2), 0, false},
		{"-3", 0, false},
		{int64(0), 0, false},
		{true, 0, false},
		{nil, 0, false},
	}
	for _, tc := range cases {
		got, err := toInt(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("toInt(%v) = %d, %v; want %d, nil", tc.in, got, err, tc.want)
			}
		} else if err == nil {
			t.Errorf("toInt(%v) = %d; debe rechazarlo", tc.in, got)
		}
	}
}

func newTestMCP(t *testing.T) (*server, *[]string) {
	t.Helper()
	var calls []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(ts.Close)
	s := &server{base: ts.URL, token: "prueba", http: ts.Client()}
	return s, &calls
}

func TestWriteChapterExigeExactamenteUnID(t *testing.T) {
	s, calls := newTestMCP(t)

	if _, err := s.writeChapter(map[string]any{"novel_id": float64(1), "chapter_id": float64(2), "content": "x"}); err == nil {
		t.Error("aceptar novel_id y chapter_id a la vez debe fallar")
	}
	if _, err := s.writeChapter(map[string]any{"content": "x"}); err == nil {
		t.Error("faltar ambos ids debe fallar")
	}
	if _, err := s.writeChapter(map[string]any{"novel_id": nil, "chapter_id": float64(2), "content": "x"}); err != nil {
		t.Errorf("novel_id nulo debe ignorarse: %v", err)
	}
	if len(*calls) != 1 || (*calls)[0] != "PUT /v1/capitulos/2" {
		t.Errorf("llamadas = %v, want [PUT /v1/capitulos/2]", *calls)
	}

	*calls = nil
	if _, err := s.writeChapter(map[string]any{"novel_id": float64(3), "content": "x"}); err != nil {
		t.Fatalf("crear con novel_id: %v", err)
	}
	if len(*calls) != 1 || (*calls)[0] != "POST /v1/novelas/3/capitulos" {
		t.Errorf("llamadas = %v, want [POST /v1/novelas/3/capitulos]", *calls)
	}
}

func TestWriteChapterRechazaIDsInvalidos(t *testing.T) {
	s, calls := newTestMCP(t)

	for _, args := range []map[string]any{
		{"novel_id": 1.5, "content": "x"},
		{"chapter_id": 1.9, "content": "x"},
		{"chapter_id": float64(0), "content": "x"},
		{"chapter_id": "abc", "content": "x"},
	} {
		if _, err := s.writeChapter(args); err == nil {
			t.Errorf("writeChapter(%v) debe fallar", args)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("no debe llamar a la API con ids inválidos: %v", *calls)
	}
}

func TestDispatchValidaParametros(t *testing.T) {
	s, calls := newTestMCP(t)

	if _, err := s.dispatch("agregar_texto", map[string]any{"chapter_id": float64(1)}); err == nil {
		t.Error("agregar_texto sin text debe fallar")
	}
	if _, err := s.dispatch("obtener_capitulo", map[string]any{"id": 2.5}); err == nil {
		t.Error("obtener_capitulo con id fraccionario debe fallar")
	}
	if _, err := s.dispatch("desconocida", nil); err == nil {
		t.Error("una tool desconocida debe fallar")
	}
	if len(*calls) != 0 {
		t.Errorf("no debe llamar a la API: %v", *calls)
	}
}

func TestEsquemaExigeUnSoloID(t *testing.T) {
	for _, tool := range tools() {
		if tool.Name != "escribir_capitulo" {
			continue
		}
		schema := string(tool.InputSchema)
		if strings.Contains(schema, `"anyOf"`) {
			t.Error("el esquema de escribir_capitulo no debe usar anyOf (permite ambos ids)")
		}
		if !strings.Contains(schema, `"oneOf"`) {
			t.Error("el esquema de escribir_capitulo debe exigir exactamente un id con oneOf")
		}
		return
	}
	t.Error("falta la tool escribir_capitulo")
}
