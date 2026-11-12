import { useCallback, useSyncExternalStore } from "react";

/**
 * Minimal hash based router: no external dependencies and enough for the
 * three top level areas plus their detail pages.
 *
 *   #/                biblioteca
 *   #/estudio         lista de obras
 *   #/estudio/:id     editor
 *   #/leer/:id        lector
 *   #/leer/:id/:cap   lector en un capítulo concreto
 *   #/ajustes         ajustes
 */

const listeners = new Set<() => void>();

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  const onChange = () => listener();
  window.addEventListener("hashchange", onChange);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("hashchange", onChange);
  };
}

function snapshot(): string {
  const hash = window.location.hash.replace(/^#/, "");
  return hash || "/";
}

export function navigate(path: string): void {
  if (snapshot() === path) return;
  window.location.hash = path;
}

export function useRoute(): { path: string; parts: string[] } {
  const path = useSyncExternalStore(subscribe, snapshot, snapshot);
  const parts = path.split("/").filter(Boolean);
  return { path, parts };
}

/** Replaces the current hash without adding a history entry. */
export function replaceRoute(path: string): void {
  window.history.replaceState(null, "", "#" + path);
  listeners.forEach((l) => l());
}

export function useNavigate(): (path: string) => void {
  return useCallback((path: string) => navigate(path), []);
}
