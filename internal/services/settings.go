package services

import (
	"encoding/json"
	"strings"
	"unicode"

	"lorkhanlexor/internal/store"
)

// Setting keys persisted in the store settings table.
const (
	settingApp    = "app_settings"
	settingReader = "reader_settings"
	settingAgents = "agents_enabled"
)

// loadSetting decodes the JSON value stored under key into out. It reports
// whether a value existed; a corrupt value surfaces as an error.
func loadSetting(st *store.Store, key string, out any) (bool, error) {
	raw, ok, err := st.GetSetting(key)
	if err != nil || !ok {
		return ok, err
	}
	return true, json.Unmarshal([]byte(raw), out)
}

// saveSetting encodes value as JSON and persists it under key.
func saveSetting(st *store.Store, key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return st.SetSetting(key, string(data))
}

// sanitizeFilename keeps a novel title usable as a file name.
func sanitizeFilename(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return "novela"
	}
	var b strings.Builder
	for _, r := range title {
		switch {
		case unicode.IsControl(r):
			b.WriteRune(' ')
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' ||
			r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	name = strings.Trim(name, ".")
	if name == "" {
		return "novela"
	}
	if len(name) > 80 {
		runes := []rune(name)
		name = string(runes[:80])
	}
	return name
}
