import { useEffect, useState } from "react";
import {
  NovelService,
  SystemService,
  errorMessage,
  type Novel,
} from "../lib/api";
import { formatWords } from "../lib/format";
import { navigate } from "../lib/router";
import { useApp } from "../state/app";
import { EmptyState, Loading, Modal, NovelCover } from "../components/ui";

const STATUS_LABELS: Record<string, string> = {
  borrador: "Borrador",
  escritura: "Escritura",
  revision: "Revisión",
  publicado: "Publicado",
};

function statusBadge(status: string): string {
  const cls =
    status === "escritura"
      ? "badge badge-escritura"
      : status === "revision"
        ? "badge badge-revision"
        : status === "publicado"
          ? "badge badge-publicado"
          : "badge";
  return cls;
}

export default function Studio() {
  const { toast, confirm } = useApp();
  const [novels, setNovels] = useState<Novel[] | null>(null);
  const [creating, setCreating] = useState(false);
  const [newTitle, setNewTitle] = useState("");
  const [titleError, setTitleError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = () => {
    NovelService.ListNovels()
      .then(setNovels)
      .catch((err) => {
        setNovels([]);
        toast("No se pudieron cargar las obras: " + errorMessage(err), "error");
      });
  };

  useEffect(load, [toast]);

  const submitCreate = async () => {
    const title = newTitle.trim();
    if (!title) {
      setTitleError("Escribe un título para la obra.");
      return;
    }
    setBusy(true);
    try {
      const novel = await NovelService.CreateNovel({
        title,
        author: "",
        genre: "",
        synopsis: "",
        status: "borrador",
      });
      setCreating(false);
      setNewTitle("");
      setTitleError("");
      navigate(`/estudio/${novel.id}`);
    } catch (err) {
      setTitleError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  const openImport = async () => {
    try {
      const result = await SystemService.ImportNovel();
      if (result.cancelled) return;
      toast(`Obra «${result.novel.title}» importada.`, "success");
      load();
      navigate(`/estudio/${result.novel.id}`);
    } catch (err) {
      toast("No se pudo importar: " + errorMessage(err), "error");
    }
  };

  const remove = async (novel: Novel) => {
    const ok = await confirm(
      `Se eliminarán «${novel.title}» con sus ${novel.chapterCount} capítulos, fichas y progreso. Esta acción no se puede deshacer.`,
      "Eliminar obra"
    );
    if (!ok) return;
    try {
      await NovelService.DeleteNovel(novel.id);
      toast("Obra eliminada.", "info");
      load();
    } catch (err) {
      toast("No se pudo eliminar: " + errorMessage(err), "error");
    }
  };

  return (
    <div className="page">
      <div className="page-header">
        <div>
          <h1 className="page-title">Estudio de escritura</h1>
          <p className="page-subtitle">Tus obras, capítulos y fichas de trabajo.</p>
        </div>
        <div className="row">
          <button className="btn" onClick={openImport}>
            Importar…
          </button>
          <button className="btn btn-primary" onClick={() => setCreating(true)}>
            Nueva obra
          </button>
        </div>
      </div>

      {!novels ? (
        <Loading text="Abriendo el estudio…" />
      ) : novels.length === 0 ? (
        <EmptyState
          title="Aún no hay obras"
          hint="Crea tu primera novela para empezar a escribir, o importa un proyecto exportado desde otro equipo."
          action={
            <button className="btn btn-primary" onClick={() => setCreating(true)}>
              Crear la primera obra
            </button>
          }
        />
      ) : (
        <div className="card-grid">
          {novels.map((novel) => (
            <div key={novel.id} style={{ position: "relative" }}>
              <button
                className="novel-card"
                style={{ width: "100%" }}
                onClick={() => navigate(`/estudio/${novel.id}`)}
              >
                <CoverThumb novelId={novel.id} title={novel.title} />
                <div className="novel-card-body">
                  <div className="novel-card-title">{novel.title}</div>
                  <div className="row-wrap" style={{ gap: 6 }}>
                    <span className={statusBadge(novel.status)}>
                      {STATUS_LABELS[novel.status] || novel.status}
                    </span>
                    {novel.genre && <span className="badge">{novel.genre}</span>}
                  </div>
                  <div className="novel-card-foot">
                    <span>{formatWords(novel.wordCount)}</span>
                    <span>
                      {novel.chapterCount === 1 ? "1 capítulo" : `${novel.chapterCount} capítulos`}
                    </span>
                  </div>
                </div>
              </button>
              <div className="row" style={{ position: "absolute", top: 8, right: 8, gap: 4 }}>
                <button
                  className="btn btn-sm btn-icon"
                  title="Exportar obra"
                  onClick={async () => {
                    try {
                      const result = await SystemService.ExportNovel(novel.id);
                      if (!result.cancelled) {
                        toast(`Exportado a ${result.path}`, "success");
                      }
                    } catch (err) {
                      toast("No se pudo exportar: " + errorMessage(err), "error");
                    }
                  }}
                >
                  ⇪
                </button>
                <button
                  className="btn btn-sm btn-icon btn-danger"
                  title="Eliminar obra"
                  onClick={() => remove(novel)}
                >
                  ✕
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {creating && (
        <Modal title="Nueva obra" onClose={() => setCreating(false)} narrow>
          <div className="modal-form">
            <div className="field">
              <label htmlFor="nuevo-titulo">Título</label>
              <input
                id="nuevo-titulo"
                type="text"
                autoFocus
                className={titleError ? "input-error" : ""}
                value={newTitle}
                placeholder="Ej.: El faro de arena"
                onChange={(e) => {
                  setNewTitle(e.target.value);
                  setTitleError("");
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") submitCreate();
                }}
              />
              {titleError && <span className="field-error">{titleError}</span>}
            </div>
          </div>
          <div className="modal-actions">
            <button className="btn btn-ghost" onClick={() => setCreating(false)}>
              Cancelar
            </button>
            <button className="btn btn-primary" disabled={busy} onClick={submitCreate}>
              {busy ? "Creando…" : "Crear y abrir"}
            </button>
          </div>
        </Modal>
      )}
    </div>
  );
}

/** Small cover fetcher used by the studio cards. */
function CoverThumb({ novelId, title }: { novelId: number; title: string }) {
  const [base64, setBase64] = useState<string | null>(null);
  useEffect(() => {
    let alive = true;
    NovelService.GetCover(novelId)
      .then((data) => {
        if (alive) setBase64(data);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [novelId]);
  return <NovelCover base64={base64} title={title} />;
}
