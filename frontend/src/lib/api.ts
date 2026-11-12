// Thin wrappers around the generated Wails bindings. Everything the UI needs
// is re-exported here so views never import the binding paths directly.

export { NovelService, ReaderService, SystemService } from "../../bindings/lorkhanlexor/internal/services";
export type { AgentsInfo } from "../../bindings/lorkhanlexor/internal/services/models";
export type {
  AppInfo,
  AppSettings,
  BackupInfo,
  Bookmark,
  BookmarkInput,
  Chapter,
  ChapterStat,
  DailyWords,
  Entity,
  EntityInput,
  ExportResult,
  ImportResult,
  LibraryStats,
  Novel,
  NovelInput,
  Progress,
  ReaderSettings,
  ResumePoint,
  WritingStats,
} from "../../bindings/lorkhanlexor/internal/models/models";
export { AppFlush } from "../../bindings/events";

/** Extracts a user facing message from any thrown value. */
export function errorMessage(err: unknown): string {
  if (err == null) return "Error desconocido";
  if (typeof err === "string") return err;
  if (err instanceof Error) return err.message || "Error desconocido";
  if (typeof err === "object") {
    const e = err as { message?: unknown; error?: unknown; msg?: unknown };
    if (typeof e.message === "string" && e.message) return e.message;
    if (typeof e.error === "string" && e.error) return e.error;
    if (typeof e.msg === "string" && e.msg) return e.msg;
  }
  return "Error desconocido";
}

/** Converts a File into the base64 payload expected by []byte bindings. */
export function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error("No se pudo leer la imagen"));
    reader.onload = () => {
      const result = String(reader.result || "");
      const comma = result.indexOf(",");
      resolve(comma >= 0 ? result.slice(comma + 1) : result);
    };
    reader.readAsDataURL(file);
  });
}
