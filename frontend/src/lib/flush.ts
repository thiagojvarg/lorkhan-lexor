/**
 * Flush registry used by the close handshake. The editor registers a callback
 * that persists any pending text; App runs them when the Go side emits
 * "app:flush" right before the window closes, then confirms with
 * SystemService.CompleteClose().
 */

const handlers = new Set<() => Promise<void>>();

export function registerFlush(handler: () => Promise<void>): () => void {
  handlers.add(handler);
  return () => {
    handlers.delete(handler);
  };
}

/** Runs every registered flush handler and reports whether all succeeded. */
export async function runFlushHandlers(): Promise<boolean> {
  const results = await Promise.all(
    Array.from(handlers).map(async (handler) => {
      try {
        await handler();
        return true;
      } catch {
        return false;
      }
    })
  );
  return results.every(Boolean);
}

export function hasFlushHandlers(): boolean {
  return handlers.size > 0;
}
