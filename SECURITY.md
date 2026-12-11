# Política de seguridad

**Lorkhan Lexor** funciona 100% en local: no hay cuentas, servidores ni servicios externos que administren tus datos. Aun así, una vulnerabilidad (por ejemplo en el sanitizador de HTML, la API local de agentes o el manejo de proyectos importados) podría exponer tu información local, y queremos corregirla cuanto antes.

## Cómo informar una vulnerabilidad

**No abras una _issue_ pública** para reportar vulnerabilidades.

Usa el canal privado de GitHub: **Security → Report a vulnerability** en el repositorio [thiagojvarg/lorkhan-lexor](https://github.com/thiagojvarg/lorkhan-lexor).

Incluye, en la medida de lo posible:

- Descripción del problema y su impacto.
- Pasos para reproducirlo o una prueba de concepto.
- Versión afectada y plataforma (Linux, Windows o macOS).
- Ideas de mitigación, si las tienes.

## Qué esperar

- Confirmaremos la recepción del reporte y evaluaremos el caso de forma privada.
- Corregiremos el problema y coordinaremos contigo la divulgación antes de hacerlo público.
- No publicaremos ni compartiremos tus datos; pedimos lo mismo: mantener el caso en privado hasta la corrección.

## Alcance

Son especialmente relevantes los problemas que permitan:

- Ejecutar código o inyectar contenido (por ejemplo HTML/JS) a través de obras, capítulos, imágenes o proyectos importados.
- Acceder sin autorización a datos locales (base de datos, copias de seguridad, `api-token`).
- Acceder a la API local de agentes fuera de `127.0.0.1` o sin su token.
- Modificar o leer datos mediante archivos manipulados (proyectos `.lhx.json`, imágenes, copias de seguridad).

## Versiones soportadas

Las vulnerabilidades se corrigen sobre la última versión publicada. Si usas una versión anterior, actualiza antes de reportar e indica si el problema persiste.

Gracias por ayudar a mantener Lorkhan Lexor seguro.
