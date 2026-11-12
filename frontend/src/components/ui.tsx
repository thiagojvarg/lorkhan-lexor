import { useEffect, type ReactNode } from "react";
import { coverDataUrl } from "../lib/format";

/** Accessible modal wrapper used by every dialog in the app. */
export function Modal({
  title,
  children,
  onClose,
  narrow,
  wide,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  narrow?: boolean;
  wide?: boolean;
}) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const cls = narrow ? "modal modal-narrow" : wide ? "modal modal-wide" : "modal";
  return (
    <div className="modal-backdrop">
      <div className={cls} role="dialog" aria-modal="true">
        <h3 className="modal-title">{title}</h3>
        {children}
      </div>
    </div>
  );
}

/** Cover image with a typographic fallback when the novel has none. */
export function NovelCover({ base64, title }: { base64?: string | null; title: string }) {
  const url = coverDataUrl(base64);
  const initial = (title || "L").trim().charAt(0).toUpperCase();
  if (url) {
    return (
      <div className="novel-cover">
        <img src={url} alt={`Portada de ${title}`} />
      </div>
    );
  }
  return <div className="novel-cover" aria-hidden="true">{initial}</div>;
}

export function Loading({ text = "Cargando…" }: { text?: string }) {
  return <div className="loading">{text}</div>;
}

export function EmptyState({
  title,
  hint,
  action,
}: {
  title: string;
  hint: string;
  action?: ReactNode;
}) {
  return (
    <div className="empty-state">
      <h3>{title}</h3>
      <p className="muted">{hint}</p>
      {action}
    </div>
  );
}
