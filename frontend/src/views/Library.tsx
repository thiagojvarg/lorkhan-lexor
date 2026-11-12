import { useEffect, useState } from "react";
import {
  NovelService,
  ReaderService,
  errorMessage,
  type LibraryStats,
  type Novel,
  type ResumePoint,
} from "../lib/api";
import { formatNumber, formatWords, percent } from "../lib/format";
import { navigate } from "../lib/router";
import { useApp } from "../state/app";
import { EmptyState, Loading, NovelCover } from "../components/ui";

type ProgressInfo = { has: boolean; ratio: number; completed: boolean };

/** One library card: loads its cover and reading progress on mount. */
function NovelCard({ novel }: { novel: Novel }) {
  const [cover, setCover] = useState<string | null>(null);
  const [progress, setProgress] = useState<ProgressInfo | null>(null);

  useEffect(() => {
    let alive = true;
    NovelService.GetCover(novel.id)
      .then((data) => {
        if (alive) setCover(data);
      })
      .catch(() => undefined);
    ReaderService.GetProgress(novel.id)
      .then((p) => {
        if (alive) setProgress({ has: p.has, ratio: p.ratio, completed: p.completed });
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [novel.id]);

  return (
    <button className="novel-card" onClick={() => navigate(`/leer/${novel.id}`)}>
      <NovelCover base64={cover} title={novel.title} />
      <div className="novel-card-body">
        <div className="novel-card-title">{novel.title}</div>
        <div className="novel-card-meta">
          {novel.author || "Autoría sin definir"}
          {novel.genre ? ` · ${novel.genre}` : ""}
        </div>
        {progress && progress.has && (progress.completed || progress.ratio > 0) && (
          <div className="progress-track" aria-label="Progreso de lectura">
            <div
              className="progress-fill"
              style={{ width: `${percent(progress.completed ? 1 : progress.ratio)}%` }}
            />
          </div>
        )}
        <div className="novel-card-foot">
          <span>{formatWords(novel.wordCount)}</span>
          <span>
            {progress && progress.has && (progress.completed || progress.ratio > 0)
              ? progress.completed
                ? "Leída"
                : `${percent(progress.ratio)} %`
              : novel.chapterCount === 1
                ? "1 capítulo"
                : `${novel.chapterCount} capítulos`}
          </span>
        </div>
      </div>
    </button>
  );
}

export default function Library() {
  const { toast } = useApp();
  const [novels, setNovels] = useState<Novel[] | null>(null);
  const [stats, setStats] = useState<LibraryStats | null>(null);
  const [resume, setResume] = useState<ResumePoint | null>(null);
  const [genres, setGenres] = useState<string[]>([]);
  const [query, setQuery] = useState("");
  const [genre, setGenre] = useState("");
  const [searched, setSearched] = useState(false);

  useEffect(() => {
    ReaderService.LibraryStats()
      .then(setStats)
      .catch((err) => toast("No se pudieron cargar las estadísticas: " + errorMessage(err), "error"));
    ReaderService.GetResumePoint()
      .then(setResume)
      .catch(() => setResume(null));
    ReaderService.ListGenres()
      .then((list) => setGenres(list ?? []))
      .catch(() => setGenres([]));
  }, [toast]);

  // Debounced search whenever the text or genre filter changes.
  useEffect(() => {
    let alive = true;
    const timer = window.setTimeout(() => {
      ReaderService.SearchNovels(query.trim(), genre)
        .then((result) => {
          if (alive) setNovels(result);
        })
        .catch((err) => {
          if (alive) {
            setNovels([]);
            toast("No se pudo buscar: " + errorMessage(err), "error");
          }
        })
        .finally(() => {
          if (alive) setSearched(true);
        });
    }, 220);
    return () => {
      alive = false;
      window.clearTimeout(timer);
    };
  }, [query, genre, toast]);

  return (
    <div className="page">
      <div className="page-header">
        <div>
          <h1 className="page-title">Biblioteca</h1>
          <p className="page-subtitle">Lectura, progreso y marcadores de tus obras.</p>
        </div>
        {resume && resume.has && (
          <button
            className="btn btn-primary"
            onClick={() => navigate(`/leer/${resume.novelID}/${resume.chapterID}`)}
          >
            Continuar «{resume.novelTitle}»
          </button>
        )}
      </div>

      {stats && (
        <div className="stats-strip">
          <div className="stat-chip">
            <div className="stat-value">{formatNumber(stats.novels)}</div>
            <div className="stat-label">Obras</div>
          </div>
          <div className="stat-chip">
            <div className="stat-value">{formatNumber(stats.chapters)}</div>
            <div className="stat-label">Capítulos</div>
          </div>
          <div className="stat-chip">
            <div className="stat-value">{formatNumber(stats.words)}</div>
            <div className="stat-label">Palabras</div>
          </div>
        </div>
      )}

      <div className="filter-bar">
        <input
          className="grow"
          type="search"
          placeholder="Buscar por título o autoría…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          aria-label="Buscar en la biblioteca"
        />
        <select value={genre} onChange={(e) => setGenre(e.target.value)} aria-label="Filtrar por género">
          <option value="">Todos los géneros</option>
          {genres.map((g) => (
            <option key={g} value={g}>
              {g}
            </option>
          ))}
        </select>
      </div>

      {!novels || !searched ? (
        <Loading text="Abriendo la biblioteca…" />
      ) : novels.length === 0 ? (
        <EmptyState
          title={query || genre ? "Sin coincidencias" : "La biblioteca está vacía"}
          hint={
            query || genre
              ? "Prueba con otros términos o limpia los filtros."
              : "Crea tu primera obra en el Estudio de escritura y aparecerá aquí para leerse."
          }
          action={
            !query && !genre ? (
              <button className="btn btn-primary" onClick={() => navigate("/estudio")}>
                Ir al Estudio
              </button>
            ) : (
              <button
                className="btn"
                onClick={() => {
                  setQuery("");
                  setGenre("");
                }}
              >
                Limpiar filtros
              </button>
            )
          }
        />
      ) : (
        <div className="card-grid">
          {novels.map((n) => (
            <NovelCard key={n.id} novel={n} />
          ))}
        </div>
      )}
    </div>
  );
}
