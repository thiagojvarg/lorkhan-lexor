// Package textutil converts HTML fragments produced by the editor into plain
// text and computes the writing statistics derived from them.
package textutil

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// blockTags are HTML elements that separate paragraphs. A newline is emitted
// when one of them is found so adjacent words do not merge.
var blockTags = map[string]bool{
	"p": true, "div": true, "br": true, "hr": true, "li": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"blockquote": true, "pre": true, "tr": true, "section": true,
	"article": true, "header": true, "footer": true, "figure": true,
	"figcaption": true, "ul": true, "ol": true, "table": true,
}

// voidTags never have content nor a closing tag.
var voidTags = map[string]bool{
	"br": true, "hr": true, "img": true, "input": true, "wbr": true,
	"area": true, "base": true, "col": true, "embed": true, "source": true,
	"track": true,
}

// StripHTML removes markup from an HTML fragment and returns readable plain
// text. Script and style blocks are dropped entirely, block elements become
// newlines and common entities are decoded.
func StripHTML(html string) string {
	var b strings.Builder
	b.Grow(len(html))

	i := 0
	for i < len(html) {
		c := html[i]
		if c != '<' {
			b.WriteByte(c)
			i++
			continue
		}

		// Comment.
		if strings.HasPrefix(html[i:], "<!--") {
			if end := strings.Index(html[i:], "-->"); end >= 0 {
				i += end + 3
			} else {
				break
			}
			continue
		}

		// Doctype or processing instruction.
		if strings.HasPrefix(html[i:], "<!") || strings.HasPrefix(html[i:], "<?") {
			if end := strings.IndexByte(html[i:], '>'); end >= 0 {
				i += end + 1
			} else {
				break
			}
			continue
		}

		tag, end, selfClosing := parseTag(html, i)
		if end < 0 {
			// Unterminated tag: treat the rest as text.
			b.WriteString(html[i:])
			break
		}
		i = end

		name := strings.ToLower(tag)
		if name == "script" || name == "style" {
			if selfClosing || voidTags[name] {
				continue
			}
			closing := "</" + name
			idx := strings.Index(strings.ToLower(html[i:]), closing)
			if idx < 0 {
				break
			}
			// Skip until after the closing '>' of that tag.
			rest := html[i+idx:]
			if gt := strings.IndexByte(rest, '>'); gt >= 0 {
				i += idx + gt + 1
			} else {
				break
			}
			continue
		}

		if blockTags[name] {
			b.WriteByte('\n')
		}
	}
	return decodeEntities(b.String())
}

// parseTag parses an HTML tag starting at position i. It returns the tag name,
// the index just after the closing '>' and whether the tag self-closes. The
// second return value is -1 when the tag is not terminated.
func parseTag(s string, i int) (name string, end int, selfClosing bool) {
	j := i + 1
	if j < len(s) && (s[j] == '/' || s[j] == '!' || s[j] == '?') {
		j++
	}
	start := j
	for j < len(s) {
		c := s[j]
		if c == '>' || unicode.IsSpace(rune(c)) || c == '/' {
			break
		}
		j++
	}
	name = s[start:j]

	// Skip attributes, honouring quoted values so '>' inside quotes is kept.
	var quote byte
	for j < len(s) {
		c := s[j]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			j++
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case '>':
			trimmed := strings.TrimSpace(s[i+1 : j])
			selfClosing = strings.HasSuffix(trimmed, "/")
			return name, j + 1, selfClosing
		}
		j++
	}
	return name, -1, false
}

// decodeEntities replaces the HTML entities the editor can produce with their
// character equivalents.
func decodeEntities(s string) string {
	if !strings.ContainsRune(s, '&') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c != '&' {
			b.WriteByte(c)
			i++
			continue
		}
		end := strings.IndexByte(s[i:], ';')
		if end < 0 || end > 10 {
			b.WriteByte(c)
			i++
			continue
		}
		entity := s[i+1 : i+end]
		if decoded, ok := decodeEntity(entity); ok {
			b.WriteString(decoded)
			i += end + 1
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func decodeEntity(entity string) (string, bool) {
	switch entity {
	case "amp":
		return "&", true
	case "lt":
		return "<", true
	case "gt":
		return ">", true
	case "quot":
		return "\"", true
	case "apos", "#39":
		return "'", true
	case "nbsp":
		return " ", true
	case "ndash":
		return "–", true
	case "mdash":
		return "—", true
	case "hellip":
		return "…", true
	}
	if strings.HasPrefix(entity, "#x") || strings.HasPrefix(entity, "#X") {
		if n, err := strconv.ParseInt(entity[2:], 16, 32); err == nil && n > 0 && n <= unicode.MaxRune {
			return string(rune(n)), true
		}
		return "", false
	}
	if strings.HasPrefix(entity, "#") {
		if n, err := strconv.ParseInt(entity[1:], 10, 32); err == nil && n > 0 && n <= unicode.MaxRune {
			return string(rune(n)), true
		}
	}
	return "", false
}

// CountWords returns the number of whitespace delimited words in plain text.
func CountWords(plain string) int {
	words := 0
	inWord := false
	for _, r := range plain {
		if unicode.IsSpace(r) {
			inWord = false
			continue
		}
		if !inWord {
			words++
			inWord = true
		}
	}
	return words
}

// CountCharacters returns the number of runes in plain text, including spaces.
func CountCharacters(plain string) int {
	return utf8.RuneCountInString(plain)
}

// CountParagraphs returns the number of non-empty blocks in plain text.
func CountParagraphs(plain string) int {
	paragraphs := 0
	for _, line := range strings.Split(plain, "\n") {
		if strings.TrimSpace(line) != "" {
			paragraphs++
		}
	}
	return paragraphs
}

// Stats computes words, characters and paragraphs for an HTML fragment.
func Stats(html string) (words int, chars int, paragraphs int) {
	plain := StripHTML(html)
	return CountWords(plain), CountCharacters(plain), CountParagraphs(plain)
}
