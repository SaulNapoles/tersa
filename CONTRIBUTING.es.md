# Cómo contribuir a tersa

[Read in English](CONTRIBUTING.md)

Gracias por ayudar. Los issues y pull requests son bienvenidos en español o en inglés.

## Compilar y probar

Necesitas Go 1.22 o más reciente.

```bash
go test ./...          # pruebas (en Windows necesitan Git for Windows)
go vet ./...
gofmt -l .             # no debe imprimir nada
go build -o tersa .    # binario local
scripts/build.sh       # binarios de todas las plataformas en dist/
```

Para probar un cambio con salidas reales:

```bash
algun-comando | ./tersa digest --max 4000
./tersa measure bench/manifest.json   # la medición de BENCHMARKS.es.md
```

## Dónde está cada cosa

| Archivo | Qué hace |
|---|---|
| `digest.go` | Compactación de salidas: limpieza, agrupado, selección por presupuesto, resumen de JSON |
| `runner.go` | Corre comandos, conserva `cd`/`export` entre llamadas, lotes |
| `shell.go` | Elige el shell en cada sistema |
| `proc_unix.go`, `proc_windows.go` | Grupos de procesos y cómo se detienen al agotar el tiempo |
| `hook.go` | Cuándo y cómo se acorta un resultado (`shrink`), y el hook `PostToolUse` de Claude Code |
| `agents.go` | Cada agente: su archivo de configuración, cómo editarlo y su hook |
| `commands.go` | Qué programas se conocen: pruebas, compilaciones, instalaciones y listados |
| `rewrite.go` | Pone `tersa-wrap` delante de esos programas en una línea de comandos |
| `wrap.go`, `wrapname.go` | `tersa wrap` y su segundo nombre `tersa-wrap`: correr un comando y acortarlo |
| `testreport.go`, `groupfail.go` | Conservan el informe final de las pruebas que fallaron, agrupado por error cuando son muchas |
| `origin.go` | De quién es la salida: si el comando falló y si la escribieron varios programas |
| `problems.go` | Problemas de compiladores y linters: cada mensaje una vez, con sus lugares |
| `mcp.go` | Servidor MCP (JSON-RPC por stdio) y definición de herramientas |
| `store.go` | Salidas completas guardadas y `show` |
| `outline.go` | Mapas de archivos y carpetas |
| `install.go`, `doctor.go` | Configuración en cada agente y revisión de la instalación |
| `stats.go` | `tersa stats`: totales y ahorro por proyecto |
| `intent.go` | Para qué es la salida de un comando: ruido, búsqueda o contenido |
| `group.go` | Agrupado por archivo y carpeta, series de pruebas que pasan |
| `listing.go`, `gitlog.go` | Listas largas de archivos (`find`, `ls -l`), y `git log` con una línea por commit |
| `search.go`, `docs.go` | Búsquedas con muchos resultados, y la documentación larga como esquema |
| `tree.go` | Árboles (`npm ls`, `cargo tree`): conserva los primeros niveles |
| `cost.go`, `startup.go`, `tune.go` | `tersa cost`, qué llena el inicio de una sesión, y `tersa tune` |
| `measure.go`, `compare.go` | Ayudas para la medición |

## Buenas primeras contribuciones

- **Un lenguaje para `outline`:** agrega una línea en `init()` de `outline.go` con sus extensiones y expresiones regulares, y un caso en `outline_test.go`.
- **Un patrón que el resumen debe conservar:** agrégalo a `importantRe` en `digest.go`, con una prueba en `digest_test.go` que use una salida real donde se vea el problema. Que el patrón sea específico: uno que coincida con pruebas que pasan alarga todas las salidas.
- **Prueba lo que no pudimos:** Cursor (su CLI necesita una cuenta), las apps de escritorio de Antigravity y Cursor, y cualquier agente en Windows. Corre `tersa install --agent NOMBRE`, trabaja un rato y cuéntanos en un issue qué dice `tersa doctor`, con la versión del agente.
- **Un comando que no se acorta:** agrega su programa a `commands.go`, y un caso en `TestKindOf` (`rewrite_test.go`). Solo programas que terminan solos y no cambian nada fuera del proyecto.
- **Un agente nuevo:** agrega una entrada a `agentList()` en `agents.go`, un caso en `agents_test.go`, y pruébalo con `bench/agents.sh`: la documentación suele fallar en los detalles.
- **Una muestra para el corpus:** agrega una salida real a `bench/corpus/` y sus datos clave a `bench/manifest.json`. Quita antes cualquier dato privado.

## Pull requests

- Un cambio por pull request, con su prueba.
- Corre `gofmt`, `go vet` y `go test` antes de subir; la CI los corre en Linux, macOS y Windows.
- Si el cambio afecta el tamaño de las salidas, incluye el antes y después de `tersa measure bench/manifest.json`.
- Describe qué verá diferente el agente.

## Números de versión

tersa sigue el [versionado semántico](https://semver.org/lang/es/): `MAYOR.MENOR.PARCHE`.

- **Mayor:** algo deja de funcionar para quien ya usa tersa, como un comando o una opción que se quita o cambia de significado.
- **Menor:** funciones nuevas que no rompen nada.
- **Parche:** arreglos.

Mientras el mayor sea 0, cualquier cosa puede cambiar entre versiones. Lee los [cambios](CHANGELOG.es.md) antes de actualizar.

El número está en `version` (`main.go`) y debe ser la última entrada de los dos registros de cambios; una prueba lo revisa.

## Versiones

Quien mantiene el proyecto crea una etiqueta (`git tag v0.5.0 && git push --tags`). El flujo de release revisa que la etiqueta sea la versión de `main.go`, corre las pruebas en los tres sistemas, compila todas las plataformas y publica los binarios con `SHA256SUMS` y una atestación de cada archivo. En el plan gratuito de GitHub, las atestaciones necesitan que el repositorio sea público.
