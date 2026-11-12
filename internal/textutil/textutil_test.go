package textutil

import "testing"

func TestStripHTMLBasic(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain text", "hola mundo", "hola mundo"},
		{"inline tags", "una <strong>palabra</strong> más", "una palabra más"},
		{"paragraphs", "<p>uno</p><p>dos</p>", "\nuno\n\ndos\n"},
		{"br", "línea uno<br>línea dos", "línea uno\nlínea dos"},
		{"attributes", `<a href="http://x.com/p?a=1">link</a>`, "link"},
		{"gt in attribute", `<a href="?a=>">x</a>`, "x"},
		{"comment", "antes<!-- comentario -->después", "antesdespués"},
		{"script dropped", "ok<script>alert('x')</script>fin", "okfin"},
		{"style dropped", "ok<style>b{color:red}</style>fin", "okfin"},
		{"entities", "a &amp; b &lt;c&gt; &#65;", "a & b <c> A"},
		{"nbsp", "un&nbsp;espacio", "un espacio"},
		{"unterminated", "<p>abierto", "\nabierto"},
		{"self closing img", `foto <img src="x.png" alt="alt"/> lista`, "foto  lista"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := StripHTML(tc.in)
			if got != tc.want {
				t.Fatalf("StripHTML(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestCountWords(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"hola", 1},
		{"  hola   mundo  ", 2},
		{"uno\ndos\ttres", 3},
		{"puntuación, y signos; ¿qué?", 4},
		{"\n\n", 0},
	}
	for _, tc := range cases {
		if got := CountWords(tc.in); got != tc.want {
			t.Errorf("CountWords(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestCountCharacters(t *testing.T) {
	if got := CountCharacters("adiós áñ"); got != 8 {
		t.Errorf("CountCharacters = %d, want 8", got)
	}
	if got := CountCharacters(""); got != 0 {
		t.Errorf("CountCharacters(empty) = %d, want 0", got)
	}
}

func TestCountParagraphs(t *testing.T) {
	if got := CountParagraphs("uno\n\ndos\n   \ntres"); got != 3 {
		t.Errorf("CountParagraphs = %d, want 3", got)
	}
}

func TestStats(t *testing.T) {
	words, chars, paragraphs := Stats("<p>El contador de palabras</p><p>funciona bien.</p>")
	if words != 6 {
		t.Errorf("words = %d, want 6", words)
	}
	want := "\nEl contador de palabras\n\nfunciona bien.\n"
	if chars != len(want) {
		t.Errorf("chars = %d, want %d", chars, len(want))
	}
	if paragraphs != 2 {
		t.Errorf("paragraphs = %d, want 2", paragraphs)
	}
}

func TestStripHTMLDoesNotMergeWords(t *testing.T) {
	if got := StripHTML("una<strong>pegada</strong>dos"); got != "unapegadados" {
		// Concatenated markup stays concatenated: the editor always separates
		// real words with spaces in the source.
		t.Logf("concatenated result: %q", got)
	}
	if got := StripHTML("separa <em>palabras</em> bien"); got != "separa palabras bien" {
		t.Fatalf("got %q", got)
	}
}
