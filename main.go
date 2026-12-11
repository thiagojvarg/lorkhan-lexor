package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"lorkhanlexor/internal/api"
	"lorkhanlexor/internal/mcp"
	"lorkhanlexor/internal/services"
	"lorkhanlexor/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

// Close handshake states: 0 operation, 1 flushing pending edits, 2 closing.
const (
	closeIdle = iota
	closeFlushing
	closeReady
)

// RegisterEvent gives the frontend a typed binding for the flush request
// emitted just before the window closes.
func init() {
	application.RegisterEvent[string]("app:flush")
	application.RegisterEvent[string](services.EventDatos)
}

func main() {
	// `lorkhanlexor mcp` serves Model Context Protocol over stdio for agents.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		if err := mcp.Run(); err != nil {
			log.Fatal(err)
		}
		return
	}

	st, err := store.Open(services.DatabasePath())
	if err != nil {
		log.Fatalf("No se pudo abrir la base de datos: %v", err)
	}

	var closeState atomic.Int32
	var flushFailures atomic.Int32
	var mainWindow *application.WebviewWindow
	systemService := services.NewSystemService(st)

	app := application.New(application.Options{
		Name:        "Lorkhan Lexor",
		Description: "Estudio de escritura y biblioteca de lectura, 100% local",
		Services: []application.Service{
			application.NewService(services.NewNovelService(st)),
			application.NewService(services.NewReaderService(st)),
			application.NewService(systemService),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			ProgramName:   "Lorkhan Lexor",
			ApplicationID: "com.lorkhan.lexor",
		},
	})

	// Localhost API so AI agents can read and write without the GUI; the
	// settings panel toggles it through SystemService.
	agentsAPI, apiErr := api.NewServer(st, func(kind string) {
		app.Event.Emit(services.EventDatos, kind)
	})
	if apiErr != nil {
		log.Printf("API de agentes no disponible: %v", apiErr)
	} else {
		services.SetAgentsControl(agentsAPI)
		if info, e := systemService.GetAgentsInfo(); e == nil && info.Enabled {
			if e := agentsAPI.Start(); e != nil {
				log.Printf("API de agentes: %v", e)
			}
		}
	}

	// The frontend confirms the close handshake through SystemService, which
	// emits this event; releasing the real close happens here on the Go side.
	app.Event.On(services.EventCloseReady, func(e *application.CustomEvent) {
		if closeState.CompareAndSwap(closeFlushing, closeReady) && mainWindow != nil {
			mainWindow.Close()
		}
	})

	setupNativeMenu(app)

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Lorkhan Lexor",
		Width:            1280,
		Height:           840,
		MinWidth:         900,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(247, 243, 235),
		URL:              "/",
	})

	mainWindow = window

	// The frontend flushes pending edits, then confirms with CompleteClose.
	// If the frontend does not confirm in time, reset the handshake so the
	// user can retry closing after fixing any save issue instead of forcing a
	// close that could lose unsaved changes. When the render process is gone
	// no confirmation can ever arrive, so after two failed flush attempts the
	// close is honoured instead of leaving an un-closable window.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if closeState.Load() >= closeReady {
			return // All pending work is done: allow the real close.
		}
		e.Cancel()
		if closeState.CompareAndSwap(closeIdle, closeFlushing) {
			app.Event.Emit("app:flush", "close")
			go func() {
				time.Sleep(5 * time.Second)
				if closeState.CompareAndSwap(closeFlushing, closeIdle) {
					if flushFailures.Add(1) >= 2 {
						closeState.Store(closeReady)
						if mainWindow != nil {
							mainWindow.Close()
						}
					}
				}
			}()
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	if agentsAPI != nil {
		agentsAPI.Stop()
	}
	_ = st.Close()
}

// setupNativeMenu installs a small application menu. Every action is also
// available in the HTML interface, so nothing depends on this menu being
// rendered by the platform.
func setupNativeMenu(app *application.App) {
	menu := app.NewMenu()
	if runtime.GOOS == "darwin" {
		menu.AddRole(application.AppMenu)
	}
	fileMenu := menu.AddSubmenu("Archivo")
	fileMenu.Add("Cerrar ventana").SetAccelerator("CmdOrCtrl+W").OnClick(func(ctx *application.Context) {
		if window := app.Window.Current(); window != nil {
			window.Close()
		}
	})
	helpMenu := menu.AddSubmenu("Ayuda")
	helpMenu.Add("Acerca de Lorkhan Lexor").OnClick(func(ctx *application.Context) {
		app.Dialog.Info().
			SetTitle("Lorkhan Lexor").
			SetMessage("Lorkhan Lexor 1.1.11 — ecosistema Lorkhan.\nEstudio de escritura y biblioteca de lectura, 100% local.").
			Show()
	})
	app.Menu.SetApplicationMenu(menu)
}
