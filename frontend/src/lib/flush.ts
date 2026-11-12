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

/** Runs every registered flush handler, ignoring individual failures. */
export async function runFlushHandlers(): Promise<void> {
  await Promise.all(
    Array.from(handlers).map(async (handler) => {
      try {
        await handler();
      } catch {
        // Never block the shutdown because a single save failed.
      }
    })
  );
}

export function hasFlushHandlers(): boolean {
  return handlers.size > 0;
}
