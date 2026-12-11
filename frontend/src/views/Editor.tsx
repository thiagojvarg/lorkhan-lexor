import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  NovelService,
  errorMessage,
  fileToBase64,
  type Chapter,
  type Entity,
  type EntityInput,
  type Novel,
  type NovelInput,
  type WritingStats,
} from "../lib/api";
import { formatDateTime, formatNumber, formatWords } from "../lib/format";
import { navigate } from "../lib/router";
import { registerFlush } from "../lib/flush";
import {
  collectBlocks,
  extractCaret,
  getBlocksHtml,
  paginate,
  parseBlocks,
  restoreCaret,
} from "../lib/pagination";
import { countCharacters, countWords, stripHtml } from "../lib/textstats";
import { useApp } from "../state/app";
import { Loading, Modal } from "../components/ui";

const ENTITY_KINDS: Array<{ key: string; label: string }> = [
  { key: "personaje", label: "Personajes" },
  { key: "lugar", label: "Lugares" },
  { key: "acontecimiento", label: "Acontecimientos" },
  { key: "nota", label: "Notas" },
];

type SaveState = "idle" | "dirty" | "saving" | "saved" | "error";

const STATUS_OPTIONS = [
  { value: "borrador", label: "Borrador" },
  { value: "escritura", label: "Escritura" },
  { value: "revision", label: "Revisión" },
  { value: "publicado", label: "Publicado" },
];

export default function Editor({ novelId }: { novelId: number }) {
  const { toast, confirm } = useApp();

  const [novel, setNovel] = useState<Novel | null>(null);
  const [chapters, setChapters] = useState<Chapter[]>([]);
  const [current, setCurrent] = useState<{ id: number; title: string; content: string; updatedAt: string } | null>(null);
  const [stats, setStats] = useState<WritingStats | null>(null);
  const [entities, setEntities] = useState<Entity[]>([]);
  const [entityKind, setEntityKind] = useState("personaje");
  const [saveState, setSaveState] = useState<SaveState>("idle");
  const [loadingChapter, setLoadingChapter] = useState(false);
  const [metaOpen, setMetaOpen] = useState(false);
  const [fichasOpen, setFichasOpen] = useState(false);

  const surfaceRef = useRef<HTMLDivElement>(null);
  const dirtyRef = useRef(false);
  const repaginateTimer = useRef<number | undefined>(undefined);
  const commitTimer = useRef<number | undefined>(undefined);
  const commitSurfaceRef = useRef<() => void>(() => {});
  const currentRef = useRef(current);
  currentRef.current = current;
  const chaptersRef = useRef(chapters);
  chaptersRef.current = chapters;

  // ---------- loading ----------

  const loadChapters = useCallback(async (): Promise<Chapter[]> => {
    const list = (await NovelService.ListChapters(novelId)) ?? [];
    setChapters(list);
    return list;
  }, [novelId]);

  const loadStats = useCallback(async () => {
    try {
      const loaded = await NovelService.GetWritingStats(novelId);
      setStats({ ...loaded, daily: loaded.daily ?? [], chapters: loaded.chapters ?? [] });
    } catch {
      // Stats are decorative; never block the editor on them.
    }
  }, [novelId]);

  const selectChapter = useCallback(
    async (chapterID: number) => {
      if (dirtyRef.current) {
        const ok = await saveCurrentRef.current();
        if (!ok || dirtyRef.current) return;
      }
      setLoadingChapter(true);
      try {
        const full = await NovelService.GetChapter(chapterID);
        dirtyRef.current = false;
        setCurrent({ id: full.id, title: full.title, content: full.content, updatedAt: full.updatedAt });
        setSaveState("idle");
      } catch (err) {
        toast("No se pudo abrir el capítulo: " + errorMessage(err), "error");
      } finally {
        setLoadingChapter(false);
      }
    },
    [toast]
  );

  // Initial load: novel, chapters and the first chapter to edit.
  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const loaded = await NovelService.GetNovel(novelId);
        if (!alive) return;
        setNovel(loaded);
        const list = (await NovelService.ListChapters(novelId)) ?? [];
        if (!alive) return;
        setChapters(list);
        if (list.length > 0) {
          const full = await NovelService.GetChapter(list[0].id);
          if (alive) setCurrent({ id: full.id, title: full.title, content: full.content, updatedAt: full.updatedAt });
        }
        const entityList = (await NovelService.ListEntities(novelId, "")) ?? [];
        if (alive) setEntities(entityList);
        if (alive) loadStats();
      } catch (err) {
        if (alive) {
          toast("No se pudo abrir la obra: " + errorMessage(err), "error");
          navigate("/estudio");
        }
      }
    })();
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [novelId]);

  // Poll current chapter for external updates (e.g. agent API writes) to avoid overwriting.
  useEffect(() => {
    if (!current?.id) return;
    const id = current.id;
    const timer = window.setInterval(async () => {
      if (dirtyRef.current || saveState === "saving") return;
      try {
        const latest = await NovelService.GetChapter(id);
        const active = currentRef.current;
        if (!active || active.id !== id || dirtyRef.current) return;
        if (latest.content !== active.content || latest.title !== active.title) {
          if (surfaceRef.current) delete surfaceRef.current.dataset.loadedKey;
          setCurrent({ id: latest.id, title: latest.title, content: latest.content, updatedAt: latest.updatedAt });
          setSaveState("idle");
          setChapters((list) =>
            list.map((c) =>
              c.id === latest.id
                ? { ...c, title: latest.title, words: latest.words, position: latest.position, updatedAt: latest.updatedAt }
                : c
            )
          );
        }
      } catch {
        // ignore polling errors
      }
    }, 5000);
    return () => window.clearInterval(timer);
  }, [current?.id, saveState]);

  // ---------- autosave ----------

  const saveCurrent = useCallback(async (): Promise<boolean> => {
    // Flush any pending debounced serialization first so a save never stores
    // stale text (e.g. right after typing and closing the window).
    commitSurfaceRef.current();
    const active = currentRef.current;
    if (!active || !dirtyRef.current) return true;
    const contentToSave = active.content;
    const titleToSave = active.title;
    setSaveState("saving");
    try {
      const updated = await NovelService.UpdateChapter(active.id, titleToSave, contentToSave);
      const now = currentRef.current;
      const stillDirty =
        !!now && now.id === active.id && (now.content !== contentToSave || now.title !== titleToSave);
      if (!stillDirty && now && now.id === active.id) {
        dirtyRef.current = false;
        setSaveState("saved");
        // The surface already shows the saved content: mark it as loaded so the
        // render effect does not rebuild and re-paginate the whole chapter after
        // every autosave (that double work froze the editor on long chapters).
        if (surfaceRef.current) {
          surfaceRef.current.dataset.loadedKey = `${updated.id}:${updated.updatedAt}:${contentToSave.length}`;
        }
        setCurrent((cur) =>
          cur && cur.id === updated.id ? { ...cur, updatedAt: updated.updatedAt } : cur
        );
      } else if (now && now.id === active.id) {
        dirtyRef.current = true;
        setSaveState("dirty");
      }
      setChapters((list) =>
        list.map((c) =>
          c.id === updated.id
            ? { ...c, title: updated.title, words: updated.words, position: updated.position, updatedAt: updated.updatedAt }
            : c
        )
      );
      loadStats();
      return !stillDirty;
    } catch (err) {
      setSaveState("error");
      toast("No se pudo guardar el capítulo: " + errorMessage(err), "error");
      return false;
    }
  }, [loadStats, toast]);

  const saveCurrentRef = useRef(saveCurrent);
  saveCurrentRef.current = saveCurrent;

  // Debounced autosave while typing.
  useEffect(() => {
    if (!dirtyRef.current) return;
    const timer = window.setTimeout(() => saveCurrentRef.current(), 900);
    return () => window.clearTimeout(timer);
  }, [current?.content, current?.title]);

  // Retry automatically when a save failed, so text is never lost silently.
  useEffect(() => {
    if (saveState !== "error" || !dirtyRef.current) return;
    const timer = window.setTimeout(() => saveCurrentRef.current(), 4000);
    return () => window.clearTimeout(timer);
  }, [saveState]);

  // Flush hook used by the window close handshake.
  useEffect(() => {
    return registerFlush(async () => {
      if (!dirtyRef.current) return;
      const ok = await saveCurrentRef.current();
      if (!ok || dirtyRef.current) {
        throw new Error("flush failed");
      }
    });
  }, []);

  // Last chance save when the editor unmounts.
  useEffect(() => {
    return () => {
      if (repaginateTimer.current !== undefined) window.clearTimeout(repaginateTimer.current);
      if (commitTimer.current !== undefined) window.clearTimeout(commitTimer.current);
      if (dirtyRef.current) {
        void saveCurrentRef.current();
      }
    };
  }, []);

  // Re-paginates the A4 page stack after a pause in typing, keeping the caret
  // at the same plain-text position across the DOM reshuffle.
  const scheduleRepaginate = useCallback(() => {
    if (repaginateTimer.current !== undefined) window.clearTimeout(repaginateTimer.current);
    repaginateTimer.current = window.setTimeout(() => {
      repaginateTimer.current = undefined;
      const stack = surfaceRef.current;
      if (!stack) return;
      const caret = extractCaret(stack);
      const blocks = collectBlocks(stack);
      paginate(stack, blocks);
      restoreCaret(stack, caret);
    }, 140);
  }, []);

  // Serializes the surface DOM into state. Kept off the per-keystroke path:
  // typing schedules a short debounce and saves flush it synchronously, so the
  // full-document serialization runs on typing pauses instead of per key.
  const commitSurface = useCallback(() => {
    if (commitTimer.current !== undefined) {
      window.clearTimeout(commitTimer.current);
      commitTimer.current = undefined;
    }
    const surface = surfaceRef.current;
    const active = currentRef.current;
    if (!surface || !active) return;
    const content = getBlocksHtml(surface);
    if (content === active.content) return;
    dirtyRef.current = true;
    const next = { ...active, content };
    // Keep the ref in sync so a save that runs before the re-render sees the
    // just-committed content instead of the previous state.
    currentRef.current = next;
    setCurrent(next);
    scheduleRepaginate();
  }, [scheduleRepaginate]);

  const applySurfaceChange = useCallback(() => {
    dirtyRef.current = true;
    setSaveState("dirty");
    if (commitTimer.current !== undefined) window.clearTimeout(commitTimer.current);
    commitTimer.current = window.setTimeout(() => {
      commitTimer.current = undefined;
      commitSurface();
    }, 250);
  }, [commitSurface]);

  commitSurfaceRef.current = commitSurface;

  const setChapterTitle = useCallback((title: string) => {
    const active = currentRef.current;
    if (!active) return;
    dirtyRef.current = true;
    setSaveState("dirty");
    setCurrent({ ...active, title });
  }, []);

  // Loads/reloads the HTML into the page stack when the active chapter changes
  // or when an external (clean) update is applied. Never clobber local edits.
  useEffect(() => {
    const surface = surfaceRef.current;
    if (!surface || !current) return;
    const key = `${current.id}:${current.updatedAt}:${current.content.length}`;
    if (surface.dataset.loadedKey === key) return;
    if (dirtyRef.current) return;
    if (!surface.dataset.placeholder) {
      surface.dataset.placeholder = "Empieza a escribir tu historia…";
    }
    paginate(surface, parseBlocks(current.content));
    surface.dataset.loadedKey = key;
    surface.dataset.chapterId = String(current.id);
  }, [current?.id, current?.updatedAt, current?.content]);

  const exec = useCallback(
    (command: string, value?: string) => {
      surfaceRef.current?.focus();
      document.execCommand(command, false, value);
      applySurfaceChange();
    },
    [applySurfaceChange]
  );

  // ---------- chapters ----------

  const addChapter = async () => {
    try {
      const chapter = await NovelService.CreateChapter(novelId, "");
      await loadChapters();
      await selectChapter(chapter.id);
    } catch (err) {
      toast("No se pudo crear el capítulo: " + errorMessage(err), "error");
    }
  };

  const removeChapter = async (chapter: Chapter) => {
    const ok = await confirm(
      `Se eliminará «${chapter.title || "Capítulo sin título"}» (${formatWords(chapter.words)}). Esta acción no se puede deshacer.`,
      "Eliminar capítulo"
    );
    if (!ok) return;
    if (currentRef.current?.id === chapter.id) dirtyRef.current = false;
    try {
      await NovelService.DeleteChapter(chapter.id);
      const list = await loadChapters();
      if (currentRef.current?.id === chapter.id) {
        setCurrent(null);
        if (list.length > 0) {
          await selectChapter(list[Math.min(chapter.position, list.length - 1)].id);
        }
      }
      loadStats();
    } catch (err) {
      toast("No se pudo eliminar: " + errorMessage(err), "error");
    }
  };

  const moveChapter = async (chapter: Chapter, direction: -1 | 1) => {
    const ids = chaptersRef.current.map((c) => c.id);
    const index = ids.indexOf(chapter.id);
    const target = index + direction;
    if (index < 0 || target < 0 || target >= ids.length) return;
    if (dirtyRef.current) {
      const ok = await saveCurrentRef.current();
      if (!ok || dirtyRef.current) return;
    }
    [ids[index], ids[target]] = [ids[target], ids[index]];
    try {
      await NovelService.ReorderChapters(novelId, ids);
      await loadChapters();
    } catch (err) {
      toast("No se pudo reordenar: " + errorMessage(err), "error");
    }
  };

  // ---------- story bible ----------

  const refreshEntities = useCallback(async () => {
    try {
      setEntities((await NovelService.ListEntities(novelId, "")) ?? []);
    } catch {
      // The panel simply stays empty when loading fails.
    }
  }, [novelId]);

  useEffect(() => {
    void refreshEntities();
  }, [refreshEntities, entityKind]);

  const visibleEntities = useMemo(
    () => entities.filter((e) => e.kind === entityKind),
    [entities, entityKind]
  );

  // Word/character counts for the footer. Memoized on the committed content so
  // typing never recomputes them: they run when the content state changes,
  // not on every keystroke.
  const liveStats = useMemo(() => {
    const plain = current ? stripHtml(current.content) : "";
    return { words: countWords(plain), chars: countCharacters(plain) };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [current?.content]);

  if (!novel) return <Loading text="Abriendo la obra…" />;

  return (
    <div className="studio-layout">
      {/* ---------- chapters sidebar ---------- */}
      <aside className="studio-side">
        <div className="studio-side-head">
          <button className="btn btn-ghost btn-sm" onClick={() => navigate("/estudio")}>
            ← Volver al estudio
          </button>
          <div className="row">
            <strong style={{ fontFamily: "var(--font-display)", flex: 1, overflow: "hidden", textOverflow: "ellipsis" }}>
              {novel.title}
            </strong>
          </div>
          <button className="btn btn-sm" onClick={() => setMetaOpen(true)}>
            Ficha de la obra
          </button>
          <button className="btn btn-sm" onClick={() => setFichasOpen(true)}>
            Fichas
          </button>
          <button className="btn btn-primary btn-sm" onClick={addChapter}>
            + Capítulo
          </button>
        </div>
        <div className="studio-side-list">
          {chapters.map((chapter, i) => (
            <div key={chapter.id} style={{ display: "flex", alignItems: "center" }}>
              <button
                className={`chapter-row${chapter.id === current?.id ? " active" : ""}`}
                onClick={() => selectChapter(chapter.id)}
                title={chapter.title}
              >
                <span className="chapter-name">{chapter.title || `Capítulo ${i + 1}`}</span>
                <span className="chapter-words">{formatNumber(chapter.words)}</span>
              </button>
              <div style={{ display: "flex", flexDirection: "column", paddingRight: 6, gap: 1 }}>
                <button
                  className="btn btn-ghost btn-sm btn-icon"
                  title="Subir capítulo"
                  disabled={i === 0}
                  onClick={() => moveChapter(chapter, -1)}
                >
                  ↑
                </button>
                <button
                  className="btn btn-ghost btn-sm btn-icon"
                  title="Bajar capítulo"
                  disabled={i === chapters.length - 1}
                  onClick={() => moveChapter(chapter, 1)}
                >
                  ↓
                </button>
              </div>
            </div>
          ))}
          {chapters.length === 0 && (
            <div style={{ padding: 16 }}>
              <p className="muted">Esta obra aún no tiene capítulos.</p>
            </div>
          )}
        </div>
      </aside>

      {/* ---------- editor ---------- */}
      <main className="studio-main">
        <div className="editor-header">
          <div className="editor-header-top">
            <input
              className="editor-title-input"
              type="text"
              value={current?.title ?? ""}
              placeholder="Título del capítulo"
              disabled={!current}
              onChange={(e) => setChapterTitle(e.target.value)}
              aria-label="Título del capítulo"
            />
            <span className={`save-state ${saveState === "saved" ? "ok" : saveState === "error" ? "err" : ""}`}>
              {saveState === "saving" && "Guardando…"}
              {saveState === "saved" && "Guardado ✓"}
              {saveState === "dirty" && "Cambios sin guardar"}
              {saveState === "error" && "Error al guardar"}
              {saveState === "idle" && (current ? `Último guardado ${formatDateTime(current.updatedAt)}` : "")}
            </span>
            <button
              className="btn btn-sm btn-danger"
              disabled={!current}
              onClick={() => {
                const active = chapters.find((c) => c.id === current?.id);
                if (active) removeChapter(active);
              }}
            >
              Eliminar capítulo
            </button>
          </div>
          <div className="editor-toolbar" role="toolbar" aria-label="Formato del texto">
            <button className="btn btn-sm" title="Negrita" onClick={() => exec("bold")}>
              <b>B</b>
            </button>
            <button className="btn btn-sm" title="Cursiva" onClick={() => exec("italic")}>
              <i>I</i>
            </button>
            <button className="btn btn-sm" title="Subrayado" onClick={() => exec("underline")}>
              <u>S</u>
            </button>
            <span className="sep" />
            <button className="btn btn-sm" title="Título" onClick={() => exec("formatBlock", "<h2>")}>
              Título
            </button>
            <button className="btn btn-sm" title="Subtítulo" onClick={() => exec("formatBlock", "<h3>")}>
              Subtítulo
            </button>
            <button className="btn btn-sm" title="Párrafo" onClick={() => exec("formatBlock", "<p>")}>
              Párrafo
            </button>
            <button className="btn btn-sm" title="Cita" onClick={() => exec("formatBlock", "<blockquote>")}>
              Cita
            </button>
            <span className="sep" />
            <button
              className="btn btn-sm"
              title="Lista"
              onClick={() => exec("insertUnorderedList")}
            >
              • Lista
            </button>
            <button
              className="btn btn-sm"
              title="Separador"
              onClick={() => exec("insertHorizontalRule")}
            >
              ─
            </button>
            <span className="sep" />
            <button className="btn btn-sm" title="Imprimir (Ctrl+P)" onClick={() => window.print()}>
              Imprimir
            </button>
          </div>
        </div>

        <div className="editor-scroll">
          {loadingChapter ? (
            <Loading text="Abriendo el capítulo…" />
          ) : current ? (
            <div
              ref={surfaceRef}
              className="page-stack editor-surface"
              contentEditable
              suppressContentEditableWarning
              role="textbox"
              aria-multiline="true"
              aria-label="Texto del capítulo"
              data-placeholder="Empieza a escribir tu historia…"
              onInput={applySurfaceChange}
              onPaste={(e) => {
                e.preventDefault();
                const text = e.clipboardData.getData("text/plain");
                document.execCommand("insertText", false, text);
                applySurfaceChange();
              }}
            />
          ) : (
            <div className="page">
              <div className="empty-state">
                <h3>Sin capítulo abierto</h3>
                <p className="muted">
                  {chapters.length === 0
                    ? "Crea el primer capítulo para empezar a escribir."
                    : "Elige un capítulo de la izquierda."}
                </p>
                <button className="btn btn-primary" onClick={addChapter}>
                  Crear capítulo
                </button>
              </div>
            </div>
          )}
          {current && (
            <div className="editor-footer">
              <span>{formatWords(liveStats.words)} · {formatNumber(liveStats.chars)} caracteres</span>
              <span>{novel.title}</span>
            </div>
          )}
        </div>
      </main>

      {/* ---------- dock: stats ---------- */}
      <aside className="dock">
        <section>
          <h3>Estadísticas</h3>
          {stats ? (
            <>
              <div className="mini-stat-grid">
                <div className="mini-stat">
                  <b>{formatNumber(stats.totalWords)}</b>
                  <span>Palabras</span>
                </div>
                <div className="mini-stat">
                  <b>{formatNumber(stats.wordsToday)}</b>
                  <span>Hoy</span>
                </div>
                <div className="mini-stat">
                  <b>{formatNumber(stats.activeDays)}</b>
                  <span>Días activos</span>
                </div>
                <div className="mini-stat">
                  <b>{formatNumber(stats.chapterCount)}</b>
                  <span>Capítulos</span>
                </div>
              </div>
              <div className="chart" title="Palabras por día (últimos 30 días)">
                {(() => {
                  const daily = stats.daily ?? [];
                  const max = Math.max(1, ...daily.map((d) => Math.abs(d.words)));
                  return daily.map((day) => {
                    const height =
                      Math.abs(day.words) === 0 ? 2 : 8 + (Math.abs(day.words) / max) * 66;
                    const today = daily[daily.length - 1]?.day === day.day;
                    return (
                      <div
                        key={day.day}
                        className={`chart-bar${today ? " today" : ""}`}
                        style={{ height: `${height}px` }}
                        title={`${day.day}: ${day.words} palabras`}
                      />
                    );
                  });
                })()}
              </div>
              <p className="muted" style={{ margin: "8px 0 0" }}>
                Último guardado: {stats.lastUpdated ? formatDateTime(stats.lastUpdated) : "—"}
              </p>
            </>
          ) : (
            <p className="muted">Calculando…</p>
          )}
        </section>
      </aside>

      {fichasOpen && (
        <Modal title="Fichas" onClose={() => setFichasOpen(false)} wide>
          <div className="segmented" style={{ marginBottom: 10 }}>
            {ENTITY_KINDS.map((k) => (
              <button
                key={k.key}
                className={entityKind === k.key ? "active" : ""}
                onClick={() => setEntityKind(k.key)}
              >
                {k.label}
              </button>
            ))}
          </div>
          <EntityForm
            novelId={novelId}
            kind={entityKind}
            onCreated={refreshEntities}
          />
          <div className="bookmark-list" style={{ marginTop: 10 }}>
            {visibleEntities.map((entity) => (
              <div key={entity.id} className="bookmark-item">
                <div className="row">
                  <strong className="grow" style={{ overflow: "hidden", textOverflow: "ellipsis" }}>
                    {entity.name}
                  </strong>
                  <button
                    className="btn btn-ghost btn-sm btn-icon btn-danger"
                    title="Eliminar ficha"
                    onClick={async () => {
                      const ok = await confirm(`¿Eliminar la ficha «${entity.name}»?`, "Eliminar ficha");
                      if (!ok) return;
                      try {
                        await NovelService.DeleteEntity(entity.id);
                        refreshEntities();
                      } catch (err) {
                        toast(errorMessage(err), "error");
                      }
                    }}
                  >
                    ✕
                  </button>
                </div>
                {entity.role && <div className="list-row-sub">{entity.role}</div>}
                {entity.description && <div className="bm-excerpt">{entity.description}</div>}
              </div>
            ))}
            {visibleEntities.length === 0 && (
              <p className="muted">Sin fichas en esta categoría.</p>
            )}
          </div>
          <div className="row" style={{ justifyContent: "flex-end", marginTop: 14 }}>
            <button className="btn btn-ghost" onClick={() => setFichasOpen(false)}>
              Cerrar
            </button>
          </div>
        </Modal>
      )}

      {metaOpen && (
        <NovelMetaModal
          novel={novel}
          onClose={() => setMetaOpen(false)}
          onSaved={(updated) => {
            setNovel(updated);
            setMetaOpen(false);
            toast("Ficha de la obra guardada.", "success");
          }}
        />
      )}
    </div>
  );
}

/** Inline creation form for story bible entries. */
function EntityForm({
  novelId,
  kind,
  onCreated,
}: {
  novelId: number;
  kind: string;
  onCreated: () => Promise<void>;
}) {
  const { toast } = useApp();
  const [name, setName] = useState("");
  const [role, setRole] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    if (!name.trim()) {
      toast("Escribe un nombre para la ficha.", "error");
      return;
    }
    setBusy(true);
    try {
      const input: EntityInput = {
        novelID: novelId,
        kind,
        name: name.trim(),
        role: role.trim(),
        description: description.trim(),
      };
      await NovelService.CreateEntity(input);
      setName("");
      setRole("");
      setDescription("");
      await onCreated();
    } catch (err) {
      toast(errorMessage(err), "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="chapter-picker">
      <input
        type="text"
        placeholder="Nombre"
        value={name}
        onChange={(e) => setName(e.target.value)}
        aria-label="Nombre de la ficha"
      />
      <input
        type="text"
        placeholder="Rol o detalle breve (opcional)"
        value={role}
        onChange={(e) => setRole(e.target.value)}
        aria-label="Rol de la ficha"
      />
      <textarea
        placeholder="Descripción (opcional)"
        value={description}
        onChange={(e) => setDescription(e.target.value)}
        aria-label="Descripción de la ficha"
      />
      <button className="btn btn-sm" disabled={busy} onClick={submit}>
        {busy ? "Añadiendo…" : "+ Añadir ficha"}
      </button>
    </div>
  );
}

/** Modal for editing the novel metadata and its cover image. */
function NovelMetaModal({
  novel,
  onClose,
  onSaved,
}: {
  novel: Novel;
  onClose: () => void;
  onSaved: (novel: Novel) => void;
}) {
  const { toast, confirm } = useApp();
  const [form, setForm] = useState({
    title: novel.title,
    author: novel.author,
    genre: novel.genre,
    synopsis: novel.synopsis,
    status: novel.status,
  });
  const [hasCover, setHasCover] = useState(novel.hasCover);
  const [busy, setBusy] = useState(false);

  const save = async () => {
    if (!form.title.trim()) {
      toast("El título no puede estar vacío.", "error");
      return;
    }
    setBusy(true);
    try {
      const input: NovelInput = {
        title: form.title.trim(),
        author: form.author.trim(),
        genre: form.genre.trim(),
        synopsis: form.synopsis.trim(),
        status: form.status,
      };
      const updated = await NovelService.UpdateNovel(novel.id, input);
      onSaved(updated);
    } catch (err) {
      toast(errorMessage(err), "error");
    } finally {
      setBusy(false);
    }
  };

  const pickCover = async (file: File | undefined) => {
    if (!file) return;
    if (file.size > 8 * 1024 * 1024) {
      toast("La imagen supera los 8 MB.", "error");
      return;
    }
    try {
      const base64 = await fileToBase64(file);
      await NovelService.SetCover(novel.id, base64);
      setHasCover(true);
      toast("Portada actualizada.", "success");
    } catch (err) {
      toast("No se pudo cargar la portada: " + errorMessage(err), "error");
    }
  };

  const removeCover = async () => {
    const ok = await confirm("¿Quitar la portada de la obra?", "Quitar portada");
    if (!ok) return;
    try {
      await NovelService.RemoveCover(novel.id);
      setHasCover(false);
    } catch (err) {
      toast(errorMessage(err), "error");
    }
  };

  return (
    <Modal title="Ficha de la obra" onClose={onClose} wide>
      <div className="modal-form">
        <div className="field">
          <label htmlFor="meta-titulo">Título</label>
          <input
            id="meta-titulo"
            type="text"
            value={form.title}
            onChange={(e) => setForm({ ...form, title: e.target.value })}
          />
        </div>
        <div className="row" style={{ gap: 14, alignItems: "flex-start" }}>
          <div className="field grow">
            <label htmlFor="meta-autor">Autoría</label>
            <input
              id="meta-autor"
              type="text"
              value={form.author}
              onChange={(e) => setForm({ ...form, author: e.target.value })}
              placeholder="Tu nombre o seudónimo"
            />
          </div>
          <div className="field grow">
            <label htmlFor="meta-genero">Género</label>
            <input
              id="meta-genero"
              type="text"
              value={form.genre}
              onChange={(e) => setForm({ ...form, genre: e.target.value })}
              placeholder="Ej.: Fantasía"
            />
          </div>
          <div className="field">
            <label htmlFor="meta-estado">Estado</label>
            <select
              id="meta-estado"
              value={form.status}
              onChange={(e) => setForm({ ...form, status: e.target.value })}
            >
              {STATUS_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>
          </div>
        </div>
        <div className="field">
          <label htmlFor="meta-sinopsis">Sinopsis</label>
          <textarea
            id="meta-sinopsis"
            rows={4}
            value={form.synopsis}
            onChange={(e) => setForm({ ...form, synopsis: e.target.value })}
            placeholder="De qué trata la obra…"
          />
        </div>
        <div className="field">
          <label>Portada</label>
          <div className="row-wrap">
            <input
              type="file"
              accept="image/png,image/jpeg,image/gif"
              onChange={(e) => pickCover(e.target.files?.[0])}
              aria-label="Elegir portada"
            />
            {hasCover && (
              <button className="btn btn-sm btn-danger" onClick={removeCover}>
                Quitar portada
              </button>
            )}
          </div>
        </div>
      </div>
      <div className="modal-actions">
        <button className="btn btn-ghost" onClick={onClose}>
          Cancelar
        </button>
        <button className="btn btn-primary" disabled={busy} onClick={save}>
          {busy ? "Guardando…" : "Guardar cambios"}
        </button>
      </div>
    </Modal>
  );
}
