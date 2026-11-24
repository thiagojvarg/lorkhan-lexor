# Lorkhan Lexor

**Lorkhan Lexor** es una aplicación de escritorio para escritura y lectura de obras literarias, parte del ecosistema **Lorkhan**. Funciona **100% en local**: tus obras, capítulos, fichas y ajustes se guardan en tu equipo, sin cuentas ni servidores externos.

Está construida con [Wails 3](https://v3.wails.io/) (backend en Go, frontend en React + TypeScript).

## Características

- **Biblioteca**: organiza tus novelas con metadatos (título, autoría, género, sinopsis, estado), portada, búsqueda y filtros por género. Muestra progreso de lectura y permite retomar donde lo dejaste.
- **Estudio de escritura**: editor por capítulos con formato enriquecido y paginación en vista A4, autoguardado, reorganización/eliminación de capítulos, fichas de obra (biblia: personajes, lugares, acontecimientos, notas) y estadísticas de escritura (palabras, caracteres, actividad diaria, progreso por capítulo).
- **Lector**: lectura cómoda con preferencias (tamaño, ancho, interlineado, tema), progreso guardado por capítulo/posición, marcadores y navegación por capítulos.
- **Datos y respaldo**: base SQLite local, copias de seguridad manuales (verificadas, con posibilidad de restaurar conservando el estado previo), exportación/importación de proyectos portables (`.lhx.json`, con capítulos, fichas y portada).
- **Tema**: claro, oscuro o automático (según el sistema).
- **API local para agentes**: un servicio HTTP en `127.0.0.1` (puerto por defecto `47321`, configurable con `LEXOR_API_PORT`) protegido por token (`X-Lexor-Token`, almacenado en `api-token`) permite a herramientas/agentes leer y escribir obras y capítulos; los cambios se reflejan en la app. Incluye un servidor MCP por stdio: `lorkhanlexor mcp`. **Se inicia habilitada por defecto** cuando no existe una preferencia guardada (solo escucha en `127.0.0.1`, no es accesible desde otros equipos); puedes desactivarla en cualquier momento desde **Ajustes → Agentes de IA** y la preferencia queda guardada para las próximas sesiones.

## Requisitos para compilar

- [Go](https://go.dev/) (ver versión en `go.mod`)
- [Node.js](https://nodejs.org/) 22+ y npm
- [Wails 3 CLI](https://v3.wails.io/) (`wails3`)
- Dependencias nativas de WebKitGTK/GTK en Linux (según la documentación de Wails para tu distribución)

## Desarrollo

```bash
# Instalar dependencias del frontend
cd frontend && npm ci && cd ..

# Ejecutar en modo desarrollo (hot-reload)
wails3 dev
```

## Compilación

```bash
# Build de producción (según la plataforma)
wails3 build
# o mediante las tareas incluidas
wails3 task build
```

Para generar artefactos empaquetados según plataforma, revisa las tareas en `Taskfile.yml` y `build/`.

## Verificación

```bash
go vet -tags gtk3 ./...
go test -tags gtk3 ./...
cd frontend && npm ci && npm run build
```

## Datos locales

Por defecto la aplicación guarda sus datos en el directorio de datos del usuario (p. ej. en Linux: `~/.local/share/Lorkhan Lexor/`):

- `lexor.db`: base de datos SQLite con tus obras y contenido.
- `api-token`: token de la API local de agentes (permisos restringidos).
- `backups/`: copias de seguridad manuales.

Estos archivos son locales y **no deben** incluirse en el repositorio.

## Estructura del proyecto

- `main.go`: punto de entrada, ventana, menú y ciclo de vida (cierre con guardado pendiente).
- `internal/`: lógica de dominio y persistencia (`store`, `models`, `services`, `api`, `mcp`, utilidades).
- `frontend/`: interfaz (React/TypeScript/Vite) y bindings generados.
- `build/`: configuración y recursos de empaquetado por plataforma.

## Licencia

Distribuido bajo la licencia MIT. Ver [LICENSE](LICENSE) para más información.
