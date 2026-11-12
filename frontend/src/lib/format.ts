/** Presentation helpers shared by every view. */

const numberFormat = new Intl.NumberFormat("es");

export function formatNumber(value: number): string {
  return numberFormat.format(Math.round(value || 0));
}

export function formatWords(value: number): string {
  const n = formatNumber(value);
  return `${n} ${value === 1 ? "palabra" : "palabras"}`;
}

export function formatBytes(bytes: number): string {
  if (!bytes || bytes < 1024) return `${bytes || 0} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value < 10 ? value.toFixed(1) : Math.round(value)} ${units[unit]}`;
}

/** Formats a RFC3339 timestamp as a friendly local date. */
export function formatDate(rfc3339: string): string {
  if (!rfc3339) return "";
  const date = new Date(rfc3339);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleDateString("es", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

export function formatDateTime(rfc3339: string): string {
  if (!rfc3339) return "";
  const date = new Date(rfc3339);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleString("es", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function percent(ratio: number): number {
  if (!Number.isFinite(ratio)) return 0;
  return Math.min(100, Math.max(0, Math.round(ratio * 100)));
}

export function coverDataUrl(base64: string | null | undefined): string | null {
  if (!base64) return null;
  return `data:image/*;base64,${base64}`;
}
