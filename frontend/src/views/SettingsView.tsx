import { useCallback, useEffect, useState } from "react";
import {
  SystemService,
  errorMessage,
  type AgentsInfo,
  type AppInfo,
  type BackupInfo,
} from "../lib/api";
import { formatBytes, formatDateTime, formatNumber } from "../lib/format";
import { useApp } from "../state/app";
import { Loading } from "../components/ui";

const THEME_OPTIONS = [
  { value: "auto", label: "Automático" },
  { value: "light", label: "Claro" },
  { value: "dark", label: "Oscuro" },
];

export default function SettingsView() {
  const { settings, updateSettings, toast, confirm } = useApp();
  const [info, setInfo] = useState<AppInfo | null>(null);
  const [backups, setBackups] = useState<BackupInfo[] | null>(null);
  const [agents, setAgents] = useState<AgentsInfo | null>(null);
  const [busy, setBusy] = useState(false);

  const loadAll = useCallback(async () => {
    try {
      setInfo(await SystemService.GetAppInfo());
    } catch (err) {
      toast("No se pudo leer la información: " + errorMessage(err), "error");
    }
    try {
      setBackups(await SystemService.ListBackups());
    } catch {
      setBackups([]);
    }
    try {
      setAgents(await SystemService.GetAgentsInfo());
    } catch {
      setAgents({ enabled: false, port: 0, tokenPath: "" });
    }
  }, [toast]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const createBackup = async () => {
    setBusy(true);
    try {
      await SystemService.CreateBackup();
      toast("Copia de seguridad creada.", "success");
      await loadAll();
    } catch (err) {
      toast("No se pudo crear la copia: " + errorMessage(err), "error");
    } finally {
      setBusy(false);
    }
  };

  const restoreBackup = async (backup: BackupInfo) => {
    const ok = await confirm(
      `La base actual se reemplazará con «${backup.name}». Se guardará una copia de seguridad del estado actual antes de restaurar y la aplicación se recargará.`,
      "Restaurar copia"
    );
    if (!ok) return;
    setBusy(true);
    try {
      await SystemService.RestoreBackup(backup.name);
      toast("Copia restaurada. Recargando…", "success");
      window.setTimeout(() => window.location.reload(), 700);
    } catch (err) {
      setBusy(false);
      toast("No se pudo restaurar: " + errorMessage(err), "error");
    }
  };

  const deleteBackup = async (backup: BackupInfo) => {
    const ok = await confirm(`¿Eliminar la copia «${backup.name}»?`, "Eliminar copia");
    if (!ok) return;
    try {
      await SystemService.DeleteBackup(backup.name);
      toast("Copia eliminada.", "info");
      await loadAll();
    } catch (err) {
      toast("No se pudo eliminar: " + errorMessage(err), "error");
    }
  };

  const toggleAgents = async () => {
    if (!agents) return;
    setBusy(true);
    try {
      const next = await SystemService.SetAgentsEnabled(!agents.enabled);
      setAgents(next);
      toast(next.enabled ? "API de agentes activada." : "API de agentes desactivada.", "success");
    } catch (err) {
      toast("No se pudo cambiar el estado: " + errorMessage(err), "error");
    } finally {
      setBusy(false);
    }
  };

  if (!info || !backups || !agents) return <Loading text="Leyendo los datos locales…" />;

  return (
    <div className="page">
      <div className="page-header">
        <div>
          <h1 className="page-title">Ajustes</h1>
          <p className="page-subtitle">Tema, datos locales y copias de seguridad.</p>
        </div>
      </div>

      <div className="settings-grid">
        <section className="settings-section">
          <h2>Apariencia</h2>
          <p className="section-desc">El tema automático sigue la configuración del sistema.</p>
          <div className="segmented" style={{ maxWidth: 360 }}>
            {THEME_OPTIONS.map((opt) => (
              <button
                key={opt.value}
                className={settings.theme === opt.value ? "active" : ""}
                onClick={() => updateSettings({ theme: opt.value })}
              >
                {opt.label}
              </button>
            ))}
          </div>
        </section>

        <section className="settings-section">
          <h2>Datos locales</h2>
          <p className="section-desc">
            Lorkhan Lexor guarda todo en este equipo: ni cuentas ni servidores de por medio.
          </p>
          <dl className="kv">
            <dt>Versión</dt>
            <dd>{info.version}</dd>
            <dt>Carpeta de datos</dt>
            <dd>{info.dataPath}</dd>
            <dt>Base de datos</dt>
            <dd>{info.databasePath}</dd>
            <dt>Tamaño</dt>
            <dd>{formatBytes(info.databaseSize)}</dd>
            <dt>Obras</dt>
            <dd>{formatNumber(info.novels)}</dd>
            <dt>Capítulos</dt>
            <dd>{formatNumber(info.chapters)}</dd>
            <dt>Palabras totales</dt>
            <dd>{formatNumber(info.totalWords)}</dd>
          </dl>
        </section>

        <section className="settings-section">
          <h2>Copias de seguridad</h2>
          <p className="section-desc">
            Copias manuales de la base completa ({formatNumber(backups.length)} disponibles).
            Las restauraciones verifican la integridad del archivo antes de aplicarlo.
          </p>
          <div className="settings-actions">
            <button className="btn btn-primary" disabled={busy} onClick={createBackup}>
              {busy ? "Trabajando…" : "Crear copia ahora"}
            </button>
            <button className="btn" onClick={() => void loadAll()}>
              Actualizar lista
            </button>
          </div>
          <div className="list-panel" style={{ marginTop: 14 }}>
            {backups.length === 0 ? (
              <div className="list-row muted">Todavía no hay copias creadas.</div>
            ) : (
              backups.map((backup) => (
                <div className="list-row" key={backup.name}>
                  <div className="grow">
                    <div className="list-row-title">{backup.name}</div>
                    <div className="list-row-sub">
                      {formatBytes(backup.sizeBytes)} · {formatDateTime(backup.createdAt)}
                    </div>
                  </div>
                  <button
                    className="btn btn-sm"
                    disabled={busy}
                    onClick={() => restoreBackup(backup)}
                  >
                    Restaurar
                  </button>
                  <button
                    className="btn btn-sm btn-danger"
                    disabled={busy}
                    onClick={() => deleteBackup(backup)}
                  >
                    Eliminar
                  </button>
                </div>
              ))
            )}
          </div>
        </section>

        <section className="settings-section">
          <h2>Agentes de IA</h2>
          <p className="section-desc">
            API local para que agentes de IA lean y escriban en tus obras (MCP o HTTP). Solo
            escucha en este equipo y exige un token; los cambios aparecen aquí solos.
          </p>
          <dl className="kv">
            <dt>Estado</dt>
            <dd>
              {agents.enabled
                ? agents.port > 0
                  ? `Activa · http://127.0.0.1:${agents.port}`
                  : "Activa"
                : "Apagada"}
            </dd>
            <dt>Token</dt>
            <dd>{agents.tokenPath}</dd>
            <dt>Servidor MCP</dt>
            <dd>lorkhanlexor mcp</dd>
          </dl>
          <div className="settings-actions">
            <button className="btn" disabled={busy} onClick={toggleAgents}>
              {agents.enabled ? "Desactivar API" : "Activar API"}
            </button>
          </div>
        </section>

        <section className="settings-section">
          <h2>Acerca de</h2>
          <p className="section-desc">
            Lorkhan Lexor — ecosistema Lorkhan. Estudio de escritura y biblioteca de lectura,
            totalmente local.
          </p>
          <div className="row-wrap">
            <span className="badge">Versión {info.version}</span>
            <span className="badge">100 % local</span>
            <span className="badge">Lorkhan</span>
          </div>
        </section>
      </div>
    </div>
  );
}
