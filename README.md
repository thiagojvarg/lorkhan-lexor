# Lorkhan Lexor

Aplicación de escritorio para escribir novelas y leer en local, construida con [Wails 3](https://v3.wails.io/) (Go + React/TypeScript + Vite) y SQLite.

## Características

- Biblioteca de novelas y gestión de capítulos.
- Editor y lector integrados (impresión a PDF mediante el diálogo del sistema).
- Progreso de lectura, marcadores y estadísticas básicas.
- Datos 100% locales en SQLite (directorio de datos del usuario).
- Respaldo y restauración de base de datos desde la app.
- API local opcional para agentes (HTTP en `127.0.0.1`, desactivable desde Ajustes) y servidor MCP por stdio (`lorkhanlexor mcp`).

## Requisitos

- Go (ver `go.mod`)
- Node.js 22+ y npm
- [Wails 3 CLI](https://v3.wails.io/) (`wails3`)
- Dependencias nativas de WebKitGTK/GTK en Linux (ver [instalación de Wails](https://v3.wails.io/getting-started/installation))

## Desarrollo

```bash
# Dependencias frontend
cd frontend && npm ci
cd ..

# Modo desarrollo (hot-reload frontend + backend)
wails3 dev
```

## Build

```bash
# Build de producción (según configuración de Wails/Taskfile)
wails3 build

# Solo frontend
cd frontend && npm run build
```

## Verificación

```bash
go vet -tags gtk3 ./...
go test -tags gtk3 ./...
cd frontend && npm run build
```

## Estructura del proyecto

- `main.go`: punto de entrada, menú, ciclo de cierre y arranque de la API de agentes.
- `internal/`: backend.
  - `api/`: API HTTP local para agentes.
  - `mcp/`: servidor MCP (stdio) cliente de la API local.
  - `models/`: modelos de dominio/DTOs.
  - `services/`: servicios expuestos a frontend y reutilizados por API/MCP.
  - `store/`: persistencia SQLite y migraciones.
  - `textutil/`: utilidades de texto.
- `frontend/`: UI en React + TypeScript (Vite).
- `build/`: configuración y recursos de empaquetado/plataformas.
- `Taskfile.yml`: tareas de build/run/package.

## Datos y configuración local

Al ejecutar la app se crean datos locales en el equipo del usuario (no forman parte del repositorio):

- Base de datos: `~/.local/share/Lorkhan Lexor/lexor.db`
- Token de la API local: `~/.local/share/Lorkhan Lexor/api-token` (permisos restringidos)
- La API de agentes escucha por defecto en `127.0.0.1:47321`, requiere cabecera `X-Lexor-Token` y puede activarse/desactivarse en **Ajustes → Agentes de IA**.

## Integración con agentes (MCP)

1. Ejecuta la app con la API local activa.
2. Usa el binario con el subcomando MCP: `./bin/lorkhanlexor mcp` (stdio).
3. Para configuraciones locales de herramientas, copia `opencode.json.example` a `opencode.json` y ajusta la ruta del binario (`opencode.json` está ignorado por git).

**Modelo de seguridad:** la API es solo local (`127.0.0.1`) y autenticada por token; está pensada para uso en la misma máquina por el usuario/herramientas de confianza.

## Contribuir

Consulta [CONTRIBUTING.md](CONTRIBUTING.md). Este repositorio incluye CI en GitHub Actions para `go vet/test` (Linux, GTK) y build de frontend.

## Licencia

[MIT](LICENSE)
