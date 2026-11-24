# Contribuir a Lorkhan Lexor

Gracias por tu interés en contribuir.

## Requisitos

- Go (la versión indicada en `go.mod`)
- Node.js 22+ y npm
- [Wails 3 CLI](https://v3.wails.io/)
- Dependencias nativas de WebKitGTK/GTK en Linux (ver documentación de Wails)

## Configuración local

```bash
git clone https://github.com/thiagojvarg/lorkhan-lexor.git
cd lorkhan-lexor
cd frontend && npm ci && cd ..
```

Ejecuta en desarrollo:

```bash
wails3 dev
```

## Verificación antes de enviar cambios

```bash
go vet -tags gtk3 ./...
go test -tags gtk3 ./...
cd frontend && npm run build
```

## Notas

- La base de datos y el token de la API de agentes se crean localmente en `~/.local/share/Lorkhan Lexor/` al ejecutar la app; no deben commitearse.
- `opencode.json` es una configuración local (ignorada por git). Puedes usar `opencode.json.example` como base.
- Evita incluir rutas absolutas personales, datos de usuario o respaldos en commits/PRs.
