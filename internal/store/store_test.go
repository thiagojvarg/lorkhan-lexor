package store

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lorkhanlexor/internal/models"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func mustCreateNovel(t *testing.T, s *Store, title string) models.Novel {
	t.Helper()
	n, err := s.CreateNovel(models.NovelInput{Title: title, Author: "Autora", Genre: "Fantasía"})
	if err != nil {
		t.Fatalf("CreateNovel: %v", err)
	}
	return n
}

func TestOpenCreatesSchemaAndPersists(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	n := mustCreateNovel(t, s, "Primera")
	if n.ChapterCount != 1 {
		t.Fatalf("nueva novela con %d capítulos, want 1", n.ChapterCount)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	got, err := s2.GetNovel(n.ID)
	if err != nil {
		t.Fatalf("GetNovel: %v", err)
	}
	if got.Title != "Primera" {
		t.Errorf("title = %q, want %q", got.Title, "Primera")
	}
}

func TestOpenPathWithSpaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "carpeta con espacios")
	s, err := Open(filepath.Join(dir, "mis datos.db"))
	if err != nil {
		t.Fatalf("Open with spaces: %v", err)
	}
	defer s.Close()
	mustCreateNovel(t, s, "Con espacios")
}

func TestCreateNovelValidation(t *testing.T) {
	s := newTestStore(t)

	if _, err := s.CreateNovel(models.NovelInput{Title: "   "}); err == nil {
		t.Fatal("expected error for empty title")
	}
	if _, err := s.CreateNovel(models.NovelInput{Title: "Ok", Status: "inventado"}); err == nil {
		t.Fatal("expected error for invalid status")
	}
	long := strings.Repeat("x", 400)
	if _, err := s.CreateNovel(models.NovelInput{Title: long}); err == nil {
		t.Fatal("expected error for long title")
	}
}

func TestNovelCRUD(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Título")

	updated, err := s.UpdateNovel(n.ID, models.NovelInput{
		Title: "Nuevo título", Author: "Autor", Genre: "Ciencia ficción",
		Synopsis: "Una sinopsis.", Status: models.StatusWriting,
	})
	if err != nil {
		t.Fatalf("UpdateNovel: %v", err)
	}
	if updated.Title != "Nuevo título" || updated.Status != models.StatusWriting {
		t.Fatalf("unexpected update result: %+v", updated)
	}

	list, err := s.ListNovels()
	if err != nil || len(list) != 1 {
		t.Fatalf("ListNovels = %v, %v", list, err)
	}

	if err := s.DeleteNovel(n.ID); err != nil {
		t.Fatalf("DeleteNovel: %v", err)
	}
	if _, err := s.GetNovel(n.ID); err != ErrNotFound {
		t.Fatalf("GetNovel after delete = %v, want ErrNotFound", err)
	}
	if err := s.DeleteNovel(n.ID); err != ErrNotFound {
		t.Fatalf("second DeleteNovel = %v, want ErrNotFound", err)
	}
}

func TestChapterLifecycle(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")

	chapters, err := s.ListChapters(n.ID)
	if err != nil || len(chapters) != 1 {
		t.Fatalf("ListChapters = %v, %v", chapters, err)
	}
	first := chapters[0]

	second, err := s.CreateChapter(n.ID, "Capítulo dos")
	if err != nil {
		t.Fatalf("CreateChapter: %v", err)
	}
	third, err := s.CreateChapter(n.ID, "")
	if err != nil {
		t.Fatalf("CreateChapter default title: %v", err)
	}
	if third.Title != "Capítulo sin título" {
		t.Errorf("default title = %q", third.Title)
	}
	if third.Position != 2 {
		t.Errorf("position = %d, want 2", third.Position)
	}

	// Autosave updates content and counters.
	updated, err := s.UpdateChapter(first.ID, "Primer capítulo", "<p>El contador sumará cinco palabras acá.</p>")
	if err != nil {
		t.Fatalf("UpdateChapter: %v", err)
	}
	if updated.Words != 6 {
		t.Errorf("words = %d, want 6", updated.Words)
	}
	novel, _ := s.GetNovel(n.ID)
	if novel.WordCount != 6 {
		t.Errorf("novel word_count = %d, want 6", novel.WordCount)
	}

	// Saving again with the same content does not change the total.
	if _, err := s.UpdateChapter(first.ID, "Primer capítulo", "<p>El contador sumará cinco palabras acá.</p>"); err != nil {
		t.Fatalf("UpdateChapter again: %v", err)
	}
	novel, _ = s.GetNovel(n.ID)
	if novel.WordCount != 6 {
		t.Errorf("novel word_count after resave = %d, want 6", novel.WordCount)
	}

	// Reorder: swap first and second.
	if err := s.ReorderChapters(n.ID, []int64{second.ID, first.ID, third.ID}); err != nil {
		t.Fatalf("ReorderChapters: %v", err)
	}
	chapters, _ = s.ListChapters(n.ID)
	if chapters[0].ID != second.ID || chapters[1].ID != first.ID || chapters[2].Position != 2 {
		t.Fatalf("order not applied: %+v", chapters)
	}
	if err := s.ReorderChapters(n.ID, []int64{first.ID}); err == nil {
		t.Fatal("expected error for incomplete order")
	}
	if err := s.ReorderChapters(n.ID, []int64{999, first.ID, second.ID}); err == nil {
		t.Fatal("expected error for unknown id in order")
	}

	// Deleting a chapter compacts positions and adjusts the word counter.
	if err := s.DeleteChapter(second.ID); err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}
	chapters, _ = s.ListChapters(n.ID)
	if len(chapters) != 2 {
		t.Fatalf("chapters after delete = %d, want 2", len(chapters))
	}
	for i, ch := range chapters {
		if ch.Position != i {
			t.Errorf("position %d = %d", i, ch.Position)
		}
	}
	if _, err := s.GetChapter(second.ID); err != ErrNotFound {
		t.Errorf("GetChapter deleted = %v, want ErrNotFound", err)
	}
}

func assertChapterPositions(t *testing.T, chapters []models.Chapter) {
	t.Helper()
	for i, ch := range chapters {
		if ch.Position != i {
			t.Errorf("position[%d] = %d, want %d (id=%d)", i, ch.Position, i, ch.ID)
		}
	}
}

func TestDeleteChapterKeepsProgressValid(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	first, _ := s.ListChapters(n.ID)
	second, err := s.CreateChapter(n.ID, "Segundo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateChapter(first[0].ID, "Uno", "<p>dos palabras</p>"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateChapter(second.ID, "Segundo", "<p>tres palabras aquí</p>"); err != nil {
		t.Fatal(err)
	}
	novel, _ := s.GetNovel(n.ID)
	beforeWords := novel.WordCount
	if _, err := s.SaveProgress(n.ID, second.ID, 0.5); err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
	if err := s.DeleteChapter(second.ID); err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}
	progress, err := s.GetProgress(n.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if !progress.Has || progress.ChapterID != first[0].ID || progress.ChapterPosition != 0 {
		t.Fatalf("progress = %+v, want re-pointed to first chapter pos 0", progress)
	}
	chapters, _ := s.ListChapters(n.ID)
	if len(chapters) != 1 {
		t.Fatalf("chapters = %d, want 1", len(chapters))
	}
	assertChapterPositions(t, chapters)
	novel, _ = s.GetNovel(n.ID)
	if novel.WordCount != beforeWords-3 {
		t.Errorf("word_count = %d, want %d (deducted once)", novel.WordCount, beforeWords-3)
	}
}

func TestDeleteChapterProgressRepointsByPosition(t *testing.T) {
	t.Run("first chapter -> next", func(t *testing.T) {
		s := newTestStore(t)
		n := mustCreateNovel(t, s, "Novela")
		first, _ := s.ListChapters(n.ID)
		second, _ := s.CreateChapter(n.ID, "Segundo")
		third, _ := s.CreateChapter(n.ID, "Tercero")
		if _, err := s.UpdateChapter(first[0].ID, "Uno", "<p>una</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(second.ID, "Dos", "<p>dos dos</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(third.ID, "Tres", "<p>tres tres tres</p>"); err != nil {
			t.Fatal(err)
		}
		novel, _ := s.GetNovel(n.ID)
		beforeWords := novel.WordCount
		if _, err := s.SaveProgress(n.ID, first[0].ID, 0.3); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteChapter(first[0].ID); err != nil {
			t.Fatalf("DeleteChapter: %v", err)
		}
		progress, err := s.GetProgress(n.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !progress.Has || progress.ChapterID != second.ID || progress.ChapterPosition != 0 {
			t.Fatalf("progress = %+v, want chapter %d pos 0", progress, second.ID)
		}
		chapters, _ := s.ListChapters(n.ID)
		if len(chapters) != 2 || chapters[0].ID != second.ID || chapters[1].ID != third.ID {
			t.Fatalf("chapters = %+v", chapters)
		}
		assertChapterPositions(t, chapters)
		novel, _ = s.GetNovel(n.ID)
		if novel.WordCount != beforeWords-1 {
			t.Errorf("word_count = %d, want %d", novel.WordCount, beforeWords-1)
		}
	})

	t.Run("intermediate chapter -> next", func(t *testing.T) {
		s := newTestStore(t)
		n := mustCreateNovel(t, s, "Novela")
		first, _ := s.ListChapters(n.ID)
		second, _ := s.CreateChapter(n.ID, "Segundo")
		third, _ := s.CreateChapter(n.ID, "Tercero")
		fourth, _ := s.CreateChapter(n.ID, "Cuarto")
		if _, err := s.UpdateChapter(first[0].ID, "Uno", "<p>una</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(second.ID, "Dos", "<p>dos dos</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(third.ID, "Tres", "<p>tres tres tres</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(fourth.ID, "Cuatro", "<p>cuatro cuatro cuatro cuatro</p>"); err != nil {
			t.Fatal(err)
		}
		novel, _ := s.GetNovel(n.ID)
		beforeWords := novel.WordCount
		if _, err := s.SaveProgress(n.ID, second.ID, 0.4); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteChapter(second.ID); err != nil {
			t.Fatalf("DeleteChapter: %v", err)
		}
		progress, err := s.GetProgress(n.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !progress.Has || progress.ChapterID != third.ID || progress.ChapterPosition != 1 {
			t.Fatalf("progress = %+v, want chapter %d pos 1", progress, third.ID)
		}
		chapters, _ := s.ListChapters(n.ID)
		if len(chapters) != 3 {
			t.Fatalf("chapters = %d, want 3", len(chapters))
		}
		assertChapterPositions(t, chapters)
		novel, _ = s.GetNovel(n.ID)
		if novel.WordCount != beforeWords-2 {
			t.Errorf("word_count = %d, want %d", novel.WordCount, beforeWords-2)
		}
	})

	t.Run("last chapter -> previous", func(t *testing.T) {
		s := newTestStore(t)
		n := mustCreateNovel(t, s, "Novela")
		first, _ := s.ListChapters(n.ID)
		second, _ := s.CreateChapter(n.ID, "Segundo")
		third, _ := s.CreateChapter(n.ID, "Tercero")
		if _, err := s.UpdateChapter(first[0].ID, "Uno", "<p>una</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(second.ID, "Dos", "<p>dos dos</p>"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateChapter(third.ID, "Tres", "<p>tres tres tres</p>"); err != nil {
			t.Fatal(err)
		}
		novel, _ := s.GetNovel(n.ID)
		beforeWords := novel.WordCount
		if _, err := s.SaveProgress(n.ID, third.ID, 0.6); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteChapter(third.ID); err != nil {
			t.Fatalf("DeleteChapter: %v", err)
		}
		progress, err := s.GetProgress(n.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !progress.Has || progress.ChapterID != second.ID || progress.ChapterPosition != 1 {
			t.Fatalf("progress = %+v, want chapter %d pos 1", progress, second.ID)
		}
		chapters, _ := s.ListChapters(n.ID)
		if len(chapters) != 2 {
			t.Fatalf("chapters = %d, want 2", len(chapters))
		}
		assertChapterPositions(t, chapters)
		novel, _ = s.GetNovel(n.ID)
		if novel.WordCount != beforeWords-3 {
			t.Errorf("word_count = %d, want %d", novel.WordCount, beforeWords-3)
		}
	})
}

func TestDeleteOnlyChapterRemovesProgress(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	chapters, _ := s.ListChapters(n.ID)
	only := chapters[0]
	if _, err := s.UpdateChapter(only.ID, "Único", "<p>cuatro palabras en total</p>"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProgress(n.ID, only.ID, 0.8); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteChapter(only.ID); err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}
	progress, err := s.GetProgress(n.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if progress.Has {
		t.Fatalf("progress = %+v, want removed", progress)
	}
	remaining, _ := s.ListChapters(n.ID)
	if len(remaining) != 0 {
		t.Fatalf("chapters = %d, want 0", len(remaining))
	}
	novel, _ := s.GetNovel(n.ID)
	if novel.WordCount != 0 {
		t.Errorf("word_count = %d, want 0", novel.WordCount)
	}
}

func TestDeleteChapterWithoutAssociatedProgress(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	first, _ := s.ListChapters(n.ID)
	second, _ := s.CreateChapter(n.ID, "Segundo")
	if _, err := s.UpdateChapter(first[0].ID, "Uno", "<p>una</p>"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateChapter(second.ID, "Dos", "<p>dos dos</p>"); err != nil {
		t.Fatal(err)
	}
	novel, _ := s.GetNovel(n.ID)
	beforeWords := novel.WordCount
	// No progress saved.
	if err := s.DeleteChapter(second.ID); err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}
	progress, err := s.GetProgress(n.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if progress.Has {
		t.Fatalf("progress = %+v, want no artificial progress", progress)
	}
	chapters, _ := s.ListChapters(n.ID)
	if len(chapters) != 1 {
		t.Fatalf("chapters = %d, want 1", len(chapters))
	}
	assertChapterPositions(t, chapters)
	novel, _ = s.GetNovel(n.ID)
	if novel.WordCount != beforeWords-2 {
		t.Errorf("word_count = %d, want %d", novel.WordCount, beforeWords-2)
	}
}

func TestEntityValidationAndCRUD(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")

	if _, err := s.CreateEntity(models.EntityInput{NovelID: n.ID, Kind: "otro", Name: "X"}); err == nil {
		t.Fatal("expected invalid kind error")
	}
	e, err := s.CreateEntity(models.EntityInput{
		NovelID: n.ID, Kind: models.EntityCharacter, Name: "Mara", Role: "Protagonista",
		Description: "Cartógrafa itinerante.",
	})
	if err != nil {
		t.Fatalf("CreateEntity: %v", err)
	}
	if _, err := s.CreateEntity(models.EntityInput{NovelID: n.ID, Kind: models.EntityCharacter, Name: "  "}); err == nil {
		t.Fatal("expected empty name error")
	}

	list, err := s.ListEntities(n.ID, models.EntityCharacter)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListEntities = %v, %v", list, err)
	}

	updated, err := s.UpdateEntity(e.ID, models.EntityInput{
		NovelID: n.ID, Kind: models.EntityCharacter, Name: "Mara Voss", Role: "Protagonista",
	})
	if err != nil || updated.Name != "Mara Voss" {
		t.Fatalf("UpdateEntity = %+v, %v", updated, err)
	}
	if err := s.DeleteEntity(e.ID); err != nil {
		t.Fatalf("DeleteEntity: %v", err)
	}
	if err := s.DeleteEntity(e.ID); err != ErrNotFound {
		t.Fatalf("second DeleteEntity = %v, want ErrNotFound", err)
	}
}

func TestSearchAndGenres(t *testing.T) {
	s := newTestStore(t)
	mustCreateNovel(t, s, "El Quijote")
	mustCreateNovel(t, s, "Rayuela")
	if _, err := s.CreateNovel(models.NovelInput{Title: "Solaris", Genre: "Ciencia ficción"}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		query, genre string
		want         int
	}{
		{"", "", 3},
		{"quijote", "", 1},
		{"QUIJOTE", "", 1},
		{"autor", "", 2}, // "El Quijote" and "Rayuela" share the author "Autora"
		{"", "ciencia ficción", 1},
		{"rayuela", "Ciencia ficción", 0},
		{"%", "", 0}, // wildcards are escaped
		{"zzz", "", 0},
	}
	for _, tc := range cases {
		got, err := s.SearchNovels(tc.query, tc.genre)
		if err != nil {
			t.Fatalf("SearchNovels(%q,%q): %v", tc.query, tc.genre, err)
		}
		if len(got) != tc.want {
			t.Errorf("SearchNovels(%q,%q) = %d results, want %d", tc.query, tc.genre, len(got), tc.want)
		}
	}

	genres, err := s.ListGenres()
	if err != nil || len(genres) != 2 || genres[0] != "Ciencia ficción" || genres[1] != "Fantasía" {
		t.Fatalf("ListGenres = %v, %v", genres, err)
	}
}

func TestProgressAndBookmarks(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	chapters, _ := s.ListChapters(n.ID)
	second, _ := s.CreateChapter(n.ID, "Segundo")

	// No progress yet.
	progress, err := s.GetProgress(n.ID)
	if err != nil || progress.Has {
		t.Fatalf("initial progress = %+v, %v", progress, err)
	}

	// Invalid ratio and foreign chapter are rejected.
	if _, err := s.SaveProgress(n.ID, chapters[0].ID, 2); err != nil {
		t.Fatalf("SaveProgress clamp: %v", err)
	}
	progress, _ = s.GetProgress(n.ID)
	if progress.Ratio != 1 {
		t.Errorf("clamped ratio = %v, want 1", progress.Ratio)
	}
	if _, err := s.SaveProgress(n.ID, 12345, 0.3); err == nil {
		t.Fatal("expected error for unknown chapter")
	}

	progress, err = s.SaveProgress(n.ID, second.ID, 0.4)
	if err != nil || !progress.Has || progress.ChapterPosition != 1 {
		t.Fatalf("SaveProgress = %+v, %v", progress, err)
	}

	// Bookmark round trip.
	bm, err := s.AddBookmark(models.BookmarkInput{
		NovelID: n.ID, ChapterID: second.ID, Label: "Escena clave", Excerpt: "El faro se apagó.", Ratio: 0.42,
	})
	if err != nil {
		t.Fatalf("AddBookmark: %v", err)
	}
	if bm.ChapterTitle != "Segundo" {
		t.Errorf("chapter title = %q", bm.ChapterTitle)
	}
	list, err := s.ListBookmarks(n.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListBookmarks = %v, %v", list, err)
	}
	if err := s.DeleteBookmark(bm.ID); err != nil {
		t.Fatalf("DeleteBookmark: %v", err)
	}
	if list, _ := s.ListBookmarks(n.ID); len(list) != 0 {
		t.Fatalf("bookmarks after delete = %v", list)
	}

	// Resume point reflects the last unfinished progress.
	resume, err := s.GetResumePoint()
	if err != nil || !resume.Has || resume.ChapterID != second.ID {
		t.Fatalf("GetResumePoint = %+v, %v", resume, err)
	}
}

func TestWritingStatsAccumulateDaily(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	chapters, _ := s.ListChapters(n.ID)

	if _, err := s.UpdateChapter(chapters[0].ID, "Uno", "<p>Una línea con varias palabras.</p>"); err != nil {
		t.Fatal(err)
	}
	// Shrink the content: the daily delta must reflect the removal too.
	if _, err := s.UpdateChapter(chapters[0].ID, "Uno", "<p>Tres palabras</p>"); err != nil {
		t.Fatal(err)
	}

	stats, err := s.GetWritingStats(n.ID)
	if err != nil {
		t.Fatalf("GetWritingStats: %v", err)
	}
	if stats.TotalWords != 2 {
		t.Errorf("TotalWords = %d, want 2", stats.TotalWords)
	}
	if stats.ChapterCount != 1 || len(stats.Chapters) != 1 || stats.Chapters[0].Words != 2 {
		t.Errorf("chapter stats = %+v", stats.Chapters)
	}
	if len(stats.Daily) != statsWindow {
		t.Fatalf("daily series length = %d, want %d", len(stats.Daily), statsWindow)
	}
	if stats.Daily[len(stats.Daily)-1].Words != 2 { // +5 then -3 for the same day
		t.Errorf("today's delta = %d, want 2", stats.Daily[len(stats.Daily)-1].Words)
	}
	if stats.WordsToday != stats.Daily[len(stats.Daily)-1].Words {
		t.Errorf("WordsToday mismatch")
	}
	if stats.TotalCharacters == 0 || stats.Paragraphs == 0 {
		t.Errorf("characters/paragraphs = %d/%d", stats.TotalCharacters, stats.Paragraphs)
	}
}

func TestCoverRoundTrip(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")

	if _, ok, err := s.GetCover(n.ID); err != nil || ok {
		t.Fatalf("GetCover empty = ok:%v err:%v", ok, err)
	}

	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 200, G: 10, B: 10, A: 255})
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()

	updated, err := s.SetCover(n.ID, data)
	if err != nil {
		t.Fatalf("SetCover: %v", err)
	}
	if !updated.HasCover {
		t.Fatal("HasCover = false after SetCover")
	}
	got, ok, err := s.GetCover(n.ID)
	if err != nil || !ok || !bytes.Equal(got, data) {
		t.Fatalf("GetCover round trip failed (ok=%v, err=%v, len=%d)", ok, err, len(got))
	}

	if err := ValidateCover([]byte("no soy imagen")); err == nil {
		t.Error("expected validation error for invalid cover bytes")
	}
	if err := ValidateCover(nil); err == nil {
		t.Error("expected validation error for empty cover")
	}

	removed, err := s.RemoveCover(n.ID)
	if err != nil || removed.HasCover {
		t.Fatalf("RemoveCover = %+v, %v", removed, err)
	}
}

func TestBackupCreateVerifyRestore(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Original")
	backupDir := filepath.Join(t.TempDir(), "copias")

	info, err := s.CreateBackup(backupDir)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if info.SizeBytes <= 0 || !strings.HasPrefix(info.Name, backupPrefix) {
		t.Fatalf("backup info = %+v", info)
	}
	if err := VerifyBackup(filepath.Join(backupDir, info.Name)); err != nil {
		t.Fatalf("VerifyBackup: %v", err)
	}

	// Modify data, then restore the snapshot.
	if _, err := s.UpdateNovel(n.ID, models.NovelInput{Title: "Modificada"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateNovel(models.NovelInput{Title: "Después de la copia"}); err != nil {
		t.Fatal(err)
	}

	backups, err := s.ListBackups(backupDir)
	if err != nil || len(backups) != 1 {
		t.Fatalf("ListBackups = %v, %v", backups, err)
	}

	if err := s.RestoreBackup(backupDir, info.Name); err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	got, err := s.GetNovel(n.ID)
	if err != nil {
		t.Fatalf("GetNovel after restore: %v", err)
	}
	if got.Title != "Original" {
		t.Errorf("title after restore = %q, want %q", got.Title, "Original")
	}
	all, _ := s.ListNovels()
	if len(all) != 1 {
		t.Errorf("novels after restore = %d, want 1", len(all))
	}
	// The pre-restore state was preserved as an extra backup.
	backups, _ = s.ListBackups(backupDir)
	if len(backups) != 2 {
		t.Errorf("backups after restore = %d, want 2 (original + seguridad)", len(backups))
	}
	// The store keeps working after a restore.
	mustCreateNovel(t, s, "Post-restauración")
}

func TestRestoreRejectsCorruptAndForeignFiles(t *testing.T) {
	s := newTestStore(t)
	backupDir := t.TempDir()

	corrupt := filepath.Join(backupDir, backupPrefix+"corrupta.db")
	if err := os.WriteFile(corrupt, []byte("esto no es una base"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreBackup(backupDir, filepath.Base(corrupt)); err == nil {
		t.Fatal("expected error restoring a corrupt file")
	}

	if err := s.RestoreBackup(backupDir, "../escape.db"); err == nil {
		t.Fatal("expected error for path traversal")
	}
	if err := s.RestoreBackup(backupDir, "inexistente.db"); err != ErrNotFound {
		t.Fatalf("missing backup = %v, want ErrNotFound", err)
	}
}

func TestDeleteBackup(t *testing.T) {
	s := newTestStore(t)
	backupDir := t.TempDir()
	info, err := s.CreateBackup(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteBackup(backupDir, info.Name); err != nil {
		t.Fatalf("DeleteBackup: %v", err)
	}
	if list, _ := s.ListBackups(backupDir); len(list) != 0 {
		t.Fatalf("backups after delete = %v", list)
	}
	if err := s.DeleteBackup(backupDir, info.Name); err != ErrNotFound {
		t.Fatalf("second DeleteBackup = %v, want ErrNotFound", err)
	}
	if err := s.DeleteBackup(backupDir, "../otro.db"); err == nil {
		t.Fatal("expected error for path traversal")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Obra exportada")
	n, err := s.UpdateNovel(n.ID, models.NovelInput{
		Title: "Obra exportada", Author: "Ana", Genre: "Drama",
		Synopsis: "Sinopsis breve.", Status: models.StatusRevision,
	})
	if err != nil {
		t.Fatal(err)
	}
	chapters, _ := s.ListChapters(n.ID)
	if _, err := s.UpdateChapter(chapters[0].ID, "Prólogo", "<p>Texto del prólogo con palabras.</p>"); err != nil {
		t.Fatal(err)
	}
	second, _ := s.CreateChapter(n.ID, "Capítulo I")
	if _, err := s.UpdateChapter(second.ID, "Capítulo I", "<p>Segundo texto.</p>"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEntity(models.EntityInput{
		NovelID: n.ID, Kind: models.EntityPlace, Name: "El faro", Description: "Sobre el acantilado.",
	}); err != nil {
		t.Fatal(err)
	}

	data, err := s.ExportProject(n.ID)
	if err != nil {
		t.Fatalf("ExportProject: %v", err)
	}
	if !strings.Contains(string(data), models.ProjectFormat) {
		t.Fatal("export does not declare the project format")
	}

	// Remove the original so the import is clearly additive.
	if err := s.DeleteNovel(n.ID); err != nil {
		t.Fatal(err)
	}
	imported, err := s.ImportProject(data)
	if err != nil {
		t.Fatalf("ImportProject: %v", err)
	}
	if imported.Title != "Obra exportada" || imported.Author != "Ana" || imported.Status != models.StatusRevision {
		t.Fatalf("imported metadata = %+v", imported)
	}
	importedChapters, _ := s.ListChapters(imported.ID)
	if len(importedChapters) != 2 || importedChapters[0].Title != "Prólogo" {
		t.Fatalf("imported chapters = %+v", importedChapters)
	}
	full, _ := s.GetChapter(importedChapters[0].ID)
	if full.Content != "<p>Texto del prólogo con palabras.</p>" {
		t.Errorf("imported content = %q", full.Content)
	}
	entities, _ := s.ListEntities(imported.ID, models.EntityPlace)
	if len(entities) != 1 || entities[0].Name != "El faro" {
		t.Errorf("imported entities = %+v", entities)
	}
	if imported.WordCount != 7 {
		t.Errorf("imported word count = %d, want 7", imported.WordCount)
	}

	// Importing the same file again creates a new copy instead of overwriting.
	again, err := s.ImportProject(data)
	if err != nil {
		t.Fatalf("second ImportProject: %v", err)
	}
	if again.ID == imported.ID {
		t.Fatal("import overwrote the existing novel")
	}
}

func TestImportRejectsForeignFiles(t *testing.T) {
	s := newTestStore(t)
	cases := []string{
		`{"format":"otro","version":1}`,
		`{"format":"lorkhan-lexor-project","version":99}`,
		`{"format":"lorkhan-lexor-project","version":1,"novel":{"title":""}}`,
		`no es json`,
		``,
	}
	for _, data := range cases {
		if _, err := s.ImportProject([]byte(data)); err == nil {
			t.Errorf("ImportProject(%q) succeeded, want error", data)
		}
	}
}

func TestImportWithCover(t *testing.T) {
	s := newTestStore(t)
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	project := `{"format":"lorkhan-lexor-project","version":1,"novel":{"id":1,"title":"Con portada","status":"borrador","cover":true},"chapters":[],"entities":[],"cover":"` +
		base64.StdEncoding.EncodeToString(buf.Bytes()) + `"}`
	n, err := s.ImportProject([]byte(project))
	if err != nil {
		t.Fatalf("ImportProject: %v", err)
	}
	if !n.HasCover {
		t.Error("HasCover = false, want true")
	}
	if _, ok, err := s.GetCover(n.ID); err != nil || !ok {
		t.Errorf("GetCover after import = ok:%v err:%v", ok, err)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	s := newTestStore(t)
	if _, ok, err := s.GetSetting("noexiste"); err != nil || ok {
		t.Fatalf("GetSetting missing = ok:%v err:%v", ok, err)
	}
	if err := s.SetSetting("reader", `{"fontSize":20}`); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	value, ok, err := s.GetSetting("reader")
	if err != nil || !ok || value != `{"fontSize":20}` {
		t.Fatalf("GetSetting = %q, %v, %v", value, ok, err)
	}
	if err := s.SetSetting("reader", `{"fontSize":22}`); err != nil {
		t.Fatal(err)
	}
	value, _, _ = s.GetSetting("reader")
	if value != `{"fontSize":22}` {
		t.Errorf("overwritten value = %q", value)
	}
}

func TestLibraryCounts(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Uno")
	chapters, _ := s.ListChapters(n.ID)
	if _, err := s.UpdateChapter(chapters[0].ID, "1", "<p>dos palabras aquí</p>"); err != nil {
		t.Fatal(err)
	}
	mustCreateNovel(t, s, "Dos")

	novels, chaptersCount, words, err := s.LibraryCounts()
	if err != nil {
		t.Fatalf("LibraryCounts: %v", err)
	}
	if novels != 2 || chaptersCount != 2 || words != 3 {
		t.Errorf("counts = novels:%d chapters:%d words:%d", novels, chaptersCount, words)
	}
}

func TestDeleteChapterBeforeProgressUpdatesPosition(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	first, _ := s.ListChapters(n.ID)
	second, _ := s.CreateChapter(n.ID, "Segundo")
	third, _ := s.CreateChapter(n.ID, "Tercero")

	if _, err := s.SaveProgress(n.ID, third.ID, 0.7); err != nil {
		t.Fatal(err)
	}
	before, err := s.GetProgress(n.ID)
	if err != nil || !before.Has || before.ChapterPosition != 2 {
		t.Fatalf("before progress = %+v, %v", before, err)
	}

	if err := s.DeleteChapter(first[0].ID); err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}

	progress, err := s.GetProgress(n.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if !progress.Has || progress.ChapterID != third.ID || progress.ChapterPosition != 1 {
		t.Fatalf("progress = %+v, want chapter %d pos 1", progress, third.ID)
	}
	if progress.Ratio != before.Ratio || progress.Completed != before.Completed || progress.UpdatedAt != before.UpdatedAt {
		t.Fatalf("progress metadata changed: before=%+v after=%+v", before, progress)
	}

	chapters, _ := s.ListChapters(n.ID)
	if len(chapters) != 2 || chapters[0].ID != second.ID || chapters[1].ID != third.ID {
		t.Fatalf("chapters = %+v", chapters)
	}
	assertChapterPositions(t, chapters)
}


func TestDeleteChapterAfterProgressKeepsPosition(t *testing.T) {
	s := newTestStore(t)
	n := mustCreateNovel(t, s, "Novela")
	first, _ := s.ListChapters(n.ID)
	second, _ := s.CreateChapter(n.ID, "Segundo")
	third, _ := s.CreateChapter(n.ID, "Tercero")

	if _, err := s.SaveProgress(n.ID, second.ID, 0.4); err != nil {
		t.Fatal(err)
	}
	before, err := s.GetProgress(n.ID)
	if err != nil || !before.Has || before.ChapterPosition != 1 {
		t.Fatalf("before progress = %+v, %v", before, err)
	}

	if err := s.DeleteChapter(third.ID); err != nil {
		t.Fatalf("DeleteChapter: %v", err)
	}

	progress, err := s.GetProgress(n.ID)
	if err != nil {
		t.Fatalf("GetProgress: %v", err)
	}
	if !progress.Has || progress.ChapterID != second.ID || progress.ChapterPosition != 1 {
		t.Fatalf("progress = %+v, want chapter %d pos 1", progress, second.ID)
	}
	if progress.Ratio != before.Ratio || progress.Completed != before.Completed || progress.UpdatedAt != before.UpdatedAt {
		t.Fatalf("progress metadata changed: before=%+v after=%+v", before, progress)
	}

	chapters, _ := s.ListChapters(n.ID)
	if len(chapters) != 2 || chapters[0].ID != first[0].ID || chapters[1].ID != second.ID {
		t.Fatalf("chapters = %+v", chapters)
	}
	assertChapterPositions(t, chapters)
}
