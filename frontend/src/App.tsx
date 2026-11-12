import { useEffect, useState } from "react";
import { Events } from "@wailsio/runtime";
import { AppFlush, SystemService } from "./lib/api";
import { runFlushHandlers } from "./lib/flush";
import { navigate, useRoute } from "./lib/router";
import { AppProvider } from "./state/app";
import Library from "./views/Library";
import Studio from "./views/Studio";
import Editor from "./views/Editor";
import Reader from "./views/Reader";
import SettingsView from "./views/SettingsView";

function TopNav({ section }: { section: string }) {
  const items = [
    { key: "", label: "Biblioteca", path: "/" },
    { key: "estudio", label: "Estudio", path: "/estudio" },
    { key: "ajustes", label: "Ajustes", path: "/ajustes" },
  ];
  return (
    <nav className="topnav" aria-label="Secciones">
      {items.map((item) => (
        <button
          key={item.key}
          className={section === item.key ? "active" : ""}
          onClick={() => navigate(item.path)}
        >
          {item.label}
        </button>
      ))}
    </nav>
  );
}

function Shell() {
  const { parts } = useRoute();
  // Bumped when an agent writes through the local API; list views remount
  // to reload. Editor and Reader keep their state (no key) on purpose.
  const [dataVersion, setDataVersion] = useState(0);

  useEffect(() => {
    const off = Events.On("datos:actualizados", () => setDataVersion((v) => v + 1));
    return off;
  }, []);

  // Close handshake: Go asks for a flush right before the window closes;
  // saving pending edits finishes with SystemService.CompleteClose().
  useEffect(() => {
    const off = Events.On(AppFlush, () => {
      void (async () => {
        try {
          await runFlushHandlers();
        } finally {
          SystemService.CompleteClose().catch(() => undefined);
        }
      })();
    });
    return off;
  }, []);

  // Ctrl/Cmd+P opens the system print dialog (WebKitGTK ignores the default).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === "p") {
        e.preventDefault();
        e.stopPropagation();
        window.print();
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, []);

  const section = parts[0] ?? "";
  let view = <Library key={dataVersion} />;
  if (section === "estudio") {
    const id = Number(parts[1]);
    view =
      parts[1] && Number.isFinite(id) && id > 0 ? (
        <Editor novelId={id} />
      ) : (
        <Studio key={dataVersion} />
      );
  } else if (section === "leer") {
    const id = Number(parts[1]);
    const cap = Number(parts[2]);
    view =
      parts[1] && Number.isFinite(id) && id > 0 ? (
        <Reader novelId={id} chapterID={Number.isFinite(cap) && cap > 0 ? cap : undefined} />
      ) : (
        <Library />
      );
  } else if (section === "ajustes") {
    view = <SettingsView />;
  }

  return (
    <div className="app-shell">
      <header className="topbar">
        <button className="brand" onClick={() => navigate("/")} title="Ir a la biblioteca">
          <img src="/mark.svg" alt="" />
          Lorkhan <em>Lexor</em>
        </button>
        <TopNav section={section === "leer" ? "" : section} />
        <span className="topbar-spacer" />
      </header>
      <main className="main-area">{view}</main>
    </div>
  );
}

export default function App() {
  return (
    <AppProvider>
      <Shell />
    </AppProvider>
  );
}
