import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import {
  NovelService,
  ReaderService,
  errorMessage,
  type Bookmark,
  type Chapter,
  type Novel,
  type Progress,
  type ReaderSettings,
} from "../lib/api";
import { percent } from "../lib/format";
import { htmlToText, sanitizeHtml } from "../lib/sanitize";
import { navigate } from "../lib/router";
import { useApp } from "../state/app";
import { Loading, Modal } from "../components/ui";

const WIDTHS: Record<string, string> = { narrow: "560px", normal: "680px", wide: "820px" };
const LINE_HEIGHTS: Record<string, number> = { compact: 1.5, normal: 1.7, relaxed: 1.95 };

export default function Reader({ novelId, chapterID }: { novelId: number; chapterID?: number }) {
  const { toast, confirm } = useApp();

  const [novel, setNovel] = useState<Novel | null>(null);
  const [chapters, setChapters] = useState<Chapter[]>([]);
  const [chapter, setChapter] = useState<Chapter | null>(null);
  const [progress, setProgress] = useState<Progress | null>(null);
  const [settings, setSettings] = useState<ReaderSettings | null>(null);
  const [bookmarks, setBookmarks] = useState<Bookmark[]>([]);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [bookmarksOpen, setBookmarksOpen] = useState(false);
  const [bookmarkModal, setBookmarkModal] = useState(false);
  const [bookmarkLabel, setBookmarkLabel] = useState("");
  const [scrollRatio, setScrollRatio] = useState(0);

  const scrollRef = useRef<HTMLDivElement>(null);
  const ratioRef = useRef(0);
  const progressTimer = useRef<number | undefined>(undefined);
  const restoreRef = useRef(true);
  const chaptersRef = useRef(chapters);
  chaptersRef.current = chapters;
  const chapterRef = useRef(chapter);
  chapterRef.current = chapter;

  // ---------- bootstrap ----------

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        const [loadedNovel, loadedChaptersRaw, loadedSettings, loadedBookmarksRaw, loadedProgress] =
          await Promise.all([
            NovelService.GetNovel(novelId),
            ReaderService.ListChapters(novelId),
            ReaderService.GetReaderSettings(),
            ReaderService.ListBookmarks(novelId),
            ReaderService.GetProgress(novelId),
          ]);
        const loadedChapters = loadedChaptersRaw ?? [];
        const loadedBookmarks = loadedBookmarksRaw ?? [];
        if (!alive) return;
        setNovel(loadedNovel);
        setChapters(loadedChapters);
        setSettings(loadedSettings);
        setBookmarks(loadedBookmarks);
        setProgress(loadedProgress);

        // Choose the chapter: explicit route > stored progress > first.
        let target = loadedChapters.find((c) => c.id === chapterID);
        if (!target && loadedProgress.has) {
          target = loadedChapters.find((c) => c.id === loadedProgress.chapterID);
        }
        if (!target) target = loadedChapters[0];
        if (target) {
          const full = await NovelService.GetChapter(target.id);
          if (alive) setChapter(full);
        }
      } catch (err) {
        if (alive) {
          const msg = "No se pudo abrir la obra: " + errorMessage(err);
          toast(msg, "error");
          navigate("/");
        }
      }
    })();
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [novelId]);

  const loadBookmarks = useCallback(async () => {
    try {
      setBookmarks((await ReaderService.ListBookmarks(novelId)) ?? []);
    } catch {
      // The panel simply stays stale when reloading fails.
    }
  }, [novelId]);

  // ---------- progress persistence ----------

  const persistProgress = useCallback(
    async (chapterID: number, ratio: number) => {
      if (!chapterID) return;
      try {
        const saved = await ReaderService.SaveProgress(novelId, chapterID, ratio);
        setProgress(saved);
      } catch {
        // Progress is best effort; reading must never be interrupted.
      }
    },
    [novelId]
  );

  const flushProgress = useCallback(async () => {
    const active = chapterRef.current;
    if (!active) return;
    if (progressTimer.current) {
      window.clearTimeout(progressTimer.current);
      progressTimer.current = undefined;
    }
    await persistProgress(active.id, ratioRef.current);
  }, [persistProgress]);

  const goToChapter = useCallback(
    async (target: Chapter) => {
      await flushProgress();
      restoreRef.current = false; // navigating manually: start at the top
      try {
        const full = await NovelService.GetChapter(target.id);
        setChapter(full);
        setScrollRatio(0);
        ratioRef.current = 0;
        scrollRef.current?.scrollTo({ top: 0 });
        if (window.location.hash !== `#/leer/${novelId}/${target.id}`) {
          window.history.replaceState(null, "", `#/leer/${novelId}/${target.id}`);
        }
      } catch (err) {
        toast("No se pudo abrir el capítulo: " + errorMessage(err), "error");
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [novelId, toast]
  );

  const handleScroll = useCallback(() => {
    const el = scrollRef.current;
    if (!el) return;
    const max = el.scrollHeight - el.clientHeight;
    const ratio = max > 8 ? Math.min(1, Math.max(0, el.scrollTop / max)) : 0;
    ratioRef.current = ratio;
    setScrollRatio(ratio);
    if (progressTimer.current) window.clearTimeout(progressTimer.current);
    progressTimer.current = window.setTimeout(() => {
      const active = chapterRef.current;
      if (active) void persistProgress(active.id, ratioRef.current);
    }, 2500);
  }, [persistProgress]);

  // Restore the stored position when the initial chapter arrives.
  useEffect(() => {
    if (!chapter || !restoreRef.current || !progress?.has) return;
    const frame = requestAnimationFrame(() => {
      const el = scrollRef.current;
      if (!el) return;
      const target = el.scrollHeight - el.clientHeight;
      const ratio = chapter.id === progress.chapterID ? progress.ratio : 0;
      if (target > 0 && ratio > 0) {
        el.scrollTop = target * ratio;
        ratioRef.current = ratio;
        setScrollRatio(ratio);
      }
      restoreRef.current = false;
    });
    return () => cancelAnimationFrame(frame);
  }, [chapter, progress]);

  // Save progress when leaving the view for good.
  useEffect(() => {
    return () => {
      if (progressTimer.current) window.clearTimeout(progressTimer.current);
      void flushProgress();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [chapter?.id]);

  // ---------- settings ----------

  const applySettings = useCallback(
    async (patch: Partial<ReaderSettings>) => {
      const next = { ...(settings ?? ReaderDefaults), ...patch };
      setSettings(next);
      try {
        const saved = await ReaderService.SetReaderSettings(next);
        setSettings(saved);
      } catch (err) {
        toast("No se pudieron guardar los ajustes: " + errorMessage(err), "error");
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [settings, toast]
  );

  // ---------- bookmarks ----------

  const createBookmark = async () => {
    const active = chapterRef.current;
    if (!active) return;
    try {
      const selection = window.getSelection()?.toString().trim() || "";
      const excerpt = selection || htmlToText(active.content).slice(0, 130);
      await ReaderService.AddBookmark({
        novelID: novelId,
        chapterID: active.id,
        label: bookmarkLabel.trim() || `Página ${Math.round(ratioRef.current * 100)} %`,
        excerpt: excerpt.slice(0, 240),
        ratio: ratioRef.current,
      });
      setBookmarkLabel("");
      setBookmarkModal(false);
      await loadBookmarks();
      toast("Marcador guardado.", "success");
    } catch (err) {
      toast("No se pudo guardar el marcador: " + errorMessage(err), "error");
    }
  };

  const jumpToBookmark = async (bookmark: Bookmark) => {
    const target = chaptersRef.current.find((c) => c.id === bookmark.chapterID);
    if (!target) return;
    if (chapterRef.current?.id !== bookmark.chapterID) {
      await goToChapter(target);
    }
    // Wait a frame so the new content has laid out.
    requestAnimationFrame(() => {
      const el = scrollRef.current;
      if (!el) return;
      const max = el.scrollHeight - el.clientHeight;
      el.scrollTo({ top: max * bookmark.ratio, behavior: "smooth" });
    });
    setBookmarksOpen(false);
  };

  const removeBookmark = async (bookmark: Bookmark) => {
    try {
      await ReaderService.DeleteBookmark(bookmark.id);
      await loadBookmarks();
    } catch (err) {
      toast(errorMessage(err), "error");
    }
  };

  // ---------- derived ----------

  const index = useMemo(
    () => chapters.findIndex((c) => c.id === chapter?.id),
    [chapters, chapter?.id]
  );

  if (!novel || !settings) return <Loading text="Preparando la lectura…" />;

  if (chapters.length === 0 || !chapter) {
    return (
      <div className="page">
        <div className="empty-state">
          <h3>Nada que leer todavía</h3>
          <p className="muted">Esta obra no tiene capítulos. Escríbelos primero en el Estudio.</p>
          <div className="row" style={{ justifyContent: "center" }}>
            <button className="btn" onClick={() => navigate("/")}>
              ← Biblioteca
            </button>
            <button className="btn btn-primary" onClick={() => navigate(`/estudio/${novelId}`)}>
              Abrir en el Estudio
            </button>
          </div>
        </div>
      </div>
    );
  }

  const html = sanitizeHtml(chapter.content).replace(
    /(?:(?:<div>(?:<br\s*\/?>|&nbsp;|\s)*<\/div>|<p>(?:<br\s*\/?>|&nbsp;|\s)*<\/p>|<br\s*\/?>)\s*)+$/i,
    "",
  );
  const prev = index > 0 ? chapters[index - 1] : null;
  const next = index >= 0 && index < chapters.length - 1 ? chapters[index + 1] : null;

  return (
    <div className="reader-shell">
      <header className="reader-toolbar" style={{ position: "relative" }}>
        <button className="btn btn-ghost btn-sm" onClick={() => navigate("/")}>
          ← Biblioteca
        </button>
        <span className="reader-book">{novel.title}</span>
        <span className="muted">
          {index + 1} / {chapters.length}
        </span>
        <span className="grow" />
        <button
          className="btn btn-sm"
          onClick={() => {
            setBookmarksOpen((v) => !v);
            setSettingsOpen(false);
            void loadBookmarks();
          }}
          title="Marcadores"
        >
          Marcadores ({bookmarks.length})
        </button>
        <button
          className="btn btn-sm"
          onClick={() => {
            setSettingsOpen((v) => !v);
            setBookmarksOpen(false);
          }}
          title="Ajustes de lectura"
        >
          Aa
        </button>
        <button className="btn btn-sm" title="Imprimir (Ctrl+P)" onClick={() => window.print()}>
          Imprimir
        </button>
        <button
          className="btn btn-primary btn-sm"
          onClick={() => setBookmarkModal(true)}
          title="Guardar marcador en la posición actual"
        >
          + Marcador
        </button>
        <div className="reader-progress" style={{ width: `${percent(scrollRatio)}%` }} />

        {settingsOpen && (
          <div className="reader-popover" role="dialog" aria-label="Ajustes de lectura">
            <h4>Tamaño</h4>
            <div className="segmented">
              {[14, 16, 18, 21, 26].map((size) => (
                <button
                  key={size}
                  className={settings.fontSize === size ? "active" : ""}
                  onClick={() => applySettings({ fontSize: size })}
                >
                  {size}
                </button>
              ))}
            </div>
            <h4>Tipografía</h4>
            <div className="segmented">
              {[
                { v: "serif", l: "Serif" },
                { v: "sans", l: "Sans" },
                { v: "mono", l: "Mono" },
              ].map((opt) => (
                <button
                  key={opt.v}
                  className={settings.fontFamily === opt.v ? "active" : ""}
                  onClick={() => applySettings({ fontFamily: opt.v })}
                >
                  {opt.l}
                </button>
              ))}
            </div>
            <h4>Ancho</h4>
            <div className="segmented">
              {[
                { v: "narrow", l: "Estrecho" },
                { v: "normal", l: "Normal" },
                { v: "wide", l: "Amplio" },
              ].map((opt) => (
                <button
                  key={opt.v}
                  className={settings.width === opt.v ? "active" : ""}
                  onClick={() => applySettings({ width: opt.v })}
                >
                  {opt.l}
                </button>
              ))}
            </div>
            <h4>Interlínea</h4>
            <div className="segmented">
              {[
                { v: "compact", l: "Compacta" },
                { v: "normal", l: "Normal" },
                { v: "relaxed", l: "Amplia" },
              ].map((opt) => (
                <button
                  key={opt.v}
                  className={settings.lineHeight === opt.v ? "active" : ""}
                  onClick={() => applySettings({ lineHeight: opt.v })}
                >
                  {opt.l}
                </button>
              ))}
            </div>
          </div>
        )}

        {bookmarksOpen && (
          <div className="reader-popover" role="dialog" aria-label="Marcadores" style={{ width: 320 }}>
            <h4>Marcadores</h4>
            <div className="bookmark-list">
              {bookmarks.map((bm) => (
                <div key={bm.id} className="bookmark-item">
                  <div className="row">
                    <strong
                      className="grow"
                      style={{ cursor: "pointer", overflow: "hidden", textOverflow: "ellipsis" }}
                      onClick={() => jumpToBookmark(bm)}
                      title="Ir al marcador"
                    >
                      {bm.label}
                    </strong>
                    <button
                      className="btn btn-ghost btn-sm btn-icon btn-danger"
                      title="Eliminar marcador"
                      onClick={() => removeBookmark(bm)}
                    >
                      ✕
                    </button>
                  </div>
                  <div className="bm-excerpt">{bm.excerpt}</div>
                  <div className="list-row-sub">{Math.round(bm.ratio * 100)} % · {bm.chapterTitle}</div>
                </div>
              ))}
              {bookmarks.length === 0 && <p className="muted">Sin marcadores en esta obra.</p>}
            </div>
          </div>
        )}
      </header>

      <div className="reader-scroll" ref={scrollRef} onScroll={handleScroll}>
        <article
          className={`reader-page reader-font-${settings.fontFamily}`}
          style={
            {
              "--reader-size": `${settings.fontSize}px`,
              "--reader-line": LINE_HEIGHTS[settings.lineHeight] ?? 1.7,
              "--reader-width": WIDTHS[settings.width] ?? "680px",
            } as CSSProperties
          }
        >
          <p style={{ color: "var(--ink-faint)", fontSize: "0.8em", textTransform: "uppercase", letterSpacing: "0.1em" }}>
            {chapter.title}
          </p>
          <div dangerouslySetInnerHTML={{ __html: html }} />
          <nav className="reader-nav">
            <button className="btn" disabled={!prev} onClick={() => prev && goToChapter(prev)}>
              ← {prev ? prev.title : "Inicio"}
            </button>
            {next ? (
              <button
                className="btn"
                onClick={async () => {
                  try {
                    await goToChapter(next);
                    // The read mark is the reading progress itself (it does not
                    // appear in the bookmarks list): it lands at the start of
                    // the next chapter.
                    const saved = await ReaderService.SaveProgress(novelId, next.id, 0);
                    setProgress(saved);
                    toast(`Capítulo marcado como leído. Tu marca quedó al inicio de «${next.title}».`, "success");
                  } catch (err) {
                    toast("No se pudo marcar el capítulo: " + errorMessage(err), "error");
                  }
                }}
              >
                Marcar capítulo como leído
              </button>
            ) : (
              <button
                className="btn btn-danger"
                onClick={async () => {
                  const ok = await confirm(
                    "¿Marcar esta obra como leída? El progreso se guardará al final del último capítulo.",
                    "Obra completada"
                  );
                  if (!ok) return;
                  try {
                    const saved = await ReaderService.SaveProgress(novelId, chapter.id, 1);
                    setProgress(saved);
                    toast("Obra marcada como leída.", "success");
                  } catch (err) {
                    toast("No se pudo marcar la obra: " + errorMessage(err), "error");
                  }
                }}
              >
                Marcar obra como leída
              </button>
            )}
            <button className="btn btn-primary" disabled={!next} onClick={() => next && goToChapter(next)}>
              {next ? next.title : "Final"} →
            </button>
          </nav>
        </article>
      </div>

      {bookmarkModal && (
        <Modal title="Nuevo marcador" onClose={() => setBookmarkModal(false)} narrow>
          <div className="modal-form">
            <div className="field">
              <label htmlFor="bm-label">Nombre (opcional)</label>
              <input
                id="bm-label"
                type="text"
                autoFocus
                value={bookmarkLabel}
                placeholder="Ej.: La revelación"
                onChange={(e) => setBookmarkLabel(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") createBookmark();
                }}
              />
            </div>
            <p className="muted" style={{ margin: 0 }}>
              Se guardará la posición actual ({Math.round(ratioRef.current * 100)} %) de «{chapter.title}».
            </p>
          </div>
          <div className="modal-actions">
            <button className="btn btn-ghost" onClick={() => setBookmarkModal(false)}>
              Cancelar
            </button>
            <button className="btn btn-primary" onClick={createBookmark}>
              Guardar
            </button>
          </div>
        </Modal>
      )}
    </div>
  );
}

const ReaderDefaults: ReaderSettings = {
  fontSize: 18,
  fontFamily: "serif",
  width: "normal",
  lineHeight: "normal",
};
