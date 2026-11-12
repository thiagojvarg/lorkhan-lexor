import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { SystemService, type AppSettings, errorMessage } from "../lib/api";

type ToastKind = "info" | "error" | "success";

type Toast = {
  id: number;
  message: string;
  kind: ToastKind;
};

type PendingConfirm = {
  message: string;
  title: string;
  resolve: (ok: boolean) => void;
};

type AppState = {
  settings: AppSettings;
  /** True until the initial settings load finished. */
  ready: boolean;
  updateSettings: (patch: Partial<AppSettings>) => Promise<void>;
  toast: (message: string, kind?: ToastKind) => void;
  confirm: (message: string, title?: string) => Promise<boolean>;
};

const defaultSettings: AppSettings = { theme: "auto", sidebarCollapsed: false };

const AppContext = createContext<AppState | null>(null);

export function useApp(): AppState {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error("useApp fuera del proveedor");
  return ctx;
}

let toastSeq = 0;

export function AppProvider({ children }: { children: ReactNode }) {
  const [settings, setSettings] = useState<AppSettings>(defaultSettings);
  const [ready, setReady] = useState(false);
  const [toasts, setToasts] = useState<Toast[]>([]);
  const [pending, setPending] = useState<PendingConfirm | null>(null);
  const timers = useRef<number[]>([]);

  useEffect(() => {
    let cancelled = false;
    SystemService.GetAppSettings()
      .then((loaded) => {
        if (!cancelled) {
          setSettings(loaded);
          setReady(true);
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setReady(true);
          pushToast("No se pudieron cargar los ajustes: " + errorMessage(err), "error");
        }
      });
    return () => {
      cancelled = true;
      timers.current.forEach((t) => window.clearTimeout(t));
    };
  }, []);

  useEffect(() => {
    const theme = settings.theme;
    const root = document.documentElement;
    if (theme === "auto") {
      const dark = window.matchMedia("(prefers-color-scheme: dark)").matches;
      root.dataset.theme = dark ? "dark" : "light";
    } else {
      root.dataset.theme = theme;
    }
  }, [settings.theme]);

  const pushToast = useCallback((message: string, kind: ToastKind = "info") => {
    const id = ++toastSeq;
    setToasts((current) => [...current, { id, message, kind }]);
    const timer = window.setTimeout(() => {
      setToasts((current) => current.filter((t) => t.id !== id));
    }, kind === "error" ? 6000 : 3500);
    timers.current.push(timer);
  }, []);

  // Keeps the latest settings available inside updateSettings without
  // re-creating it on every render.
  const settingsRef = useRef(settings);
  settingsRef.current = settings;

  const updateSettings = useCallback(async (patch: Partial<AppSettings>) => {
    setSettings((current) => ({ ...current, ...patch }));
    try {
      const saved = await SystemService.SetAppSettings({ ...settingsRef.current, ...patch });
      setSettings(saved);
    } catch (err) {
      pushToast("No se pudieron guardar los ajustes: " + errorMessage(err), "error");
    }
  }, [pushToast]);

  const confirm = useCallback((message: string, title = "Confirmar") => {
    return new Promise<boolean>((resolve) => {
      setPending({ message, title, resolve });
    });
  }, []);

  const value = useMemo<AppState>(
    () => ({ settings, ready, updateSettings, toast: pushToast, confirm }),
    [settings, ready, updateSettings, pushToast, confirm]
  );

  return (
    <AppContext.Provider value={value}>
      {children}
      <div className="toast-host" role="status" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className={`toast toast-${t.kind}`}>
            {t.message}
          </div>
        ))}
      </div>
      {pending && (
        <div className="modal-backdrop" onClick={() => {
          pending.resolve(false);
          setPending(null);
        }}>
          <div
            className="modal modal-narrow"
            role="alertdialog"
            aria-modal="true"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="modal-title">{pending.title}</h3>
            <p className="modal-text">{pending.message}</p>
            <div className="modal-actions">
              <button
                className="btn btn-ghost"
                onClick={() => {
                  pending.resolve(false);
                  setPending(null);
                }}
              >
                Cancelar
              </button>
              <button
                className="btn btn-primary"
                autoFocus
                onClick={() => {
                  pending.resolve(true);
                  setPending(null);
                }}
              >
                Aceptar
              </button>
            </div>
          </div>
        </div>
      )}
    </AppContext.Provider>
  );
}
