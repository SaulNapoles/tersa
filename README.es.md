# tersa

<p align="center"><img src="assets/banner.es.svg" alt="tersa convierte una salida larga en una breve" width="640"></p>

**Menos costo en tokens en los agentes de programación.** tersa acorta las salidas largas de terminal antes de que el agente las lea y conserva los errores, el resumen y las líneas que importan. No agrega nada a tus peticiones, y en Claude Code también te muestra a dónde se va el resto del costo y cómo bajarlo.

Funciona con **Claude Code, Codex, Antigravity, Cursor, Gemini CLI, Copilot CLI** y **OpenCode**.

En **macOS** (Intel y Apple silicon), **Linux** y **Windows**. Un solo binario, sin dependencias.

[Read in English](README.md) · [Por qué tersa: pruebas contra rtk y fastsh](COMPARISON.es.md)

Lo que lee Claude cuando falla una corrida de pruebas con 71,000 caracteres de salida, solo y con `tersa install --wrap`:

```
Claude Code solo: 10,040 caracteres         Con tersa: 481 caracteres
-----------------------------------------   ---------------------------------------------
primeros 5,000 caracteres de pruebas        Complete report of the failed tests (the 1964
... [20000 characters truncated] ...        lines before it are the run itself):
otros 5,000 caracteres de pruebas             1289 passing (2s)
                                              1 failing
(la prueba que falló y el resumen están al    1) config
final y nunca llegan)                              .enabled()
                                                     should default to false:
                                                  AssertionError [ERR_ASSERTION]: Expected …
                                                  at Context.<anonymous> (test/config.js:175:14)
```

## Por qué

Todo lo que imprime un comando entra al contexto del agente y se vuelve a enviar en cada turno siguiente. Un `git log`, un listado o una corrida de pruebas que pasa pueden meter hasta 30,000 caracteres que Claude nunca necesitó, y una corrida larga que falla pierde el final, que es donde está el error. Y cada llamada a una herramienta es una vuelta completa en la que se relee toda la conversación.

| | Qué hace | Efecto |
|---|---|---|
| **Hook** | Acorta los resultados largos antes de que el agente los vea: quita colores y barras de progreso, junta líneas repetidas o casi iguales, conserva el inicio, el final y cada error, advertencia, línea de stack y `archivo:línea`. Agrupa las búsquedas por archivo y conserva todos los resultados, con menos texto si son muchos. De una lista larga de archivos conserva todos los nombres, por carpeta, o cierra las carpetas más grandes y dice cuántos archivos tienen; de la documentación larga (`man`, `go doc`, `--help`), un esquema con sus funciones y opciones. Si fallan pruebas, conserva el informe completo de los fallos; si un compilador o un linter encuentra problemas, cada mensaje una vez con todos los lugares donde ocurre. No toca lo que el agente pidió leer (`cat`, `sed -n`, `git diff`). | Funciona con la forma en que el agente ya trabaja. No agrega tokens. |
| **`tersa cost`** (Claude Code) | Lee tus transcripciones locales y muestra qué pagas: releer la conversación, los resultados de herramientas, lo que escribe Claude y qué llena el inicio de cada sesión. | Ves qué vale la pena cambiar. |
| **`tersa tune`** (Claude Code) | Hace que Claude Code compacte antes la conversación (con su propio ajuste `autoCompactWindow`). | Las sesiones largas cuestan menos. |

Herramientas opcionales para Claude Code, con `tersa install --mcp`. Agregan unos 1,000 tokens a cada petición, por eso no vienen activadas:

| | Qué hace | Efecto |
|---|---|---|
| **`run`** | Corre un comando y devuelve la misma salida compacta, también cuando el comando falla. | Los fallos de pruebas y builds quedan cortos y completos. |
| **`run_batch`** | Corre varios comandos independientes en una sola llamada, con un presupuesto de salida compartido. | Menos idas y vueltas. |
| **`show`** | Lee líneas o coincidencias de una salida completa guardada. | No hay que volver a correr el comando para ver lo recortado. |
| **`outline`** | Mapa de un archivo (funciones, clases, títulos con número de línea) o de una carpeta. | Claude lee solo las líneas que necesita. |

Un JSON grande se resume como su forma: claves, tipos, tamaños de listas y ejemplos.

## Resultados

**Costo real en Claude Code** cuando llegan salidas largas a Claude: cinco comandos y cinco preguntas, cinco corridas por lado, modelo haiku, rtk 1.4.0. Costo en USD · turnos.

| Tarea | Sin nada | rtk | tersa | tersa contra nada | tersa contra rtk |
|---|---:|---:|---:|---:|---:|
| Express: `git log`, `npm ls`, `grep`, `ls`, `find` | 0.0110 · 6.0 | 0.0073 · 7.8 | **0.0041 · 6.2** | 63% menos | 43% menos |
| Go: `go test -v`, `go doc`, `ls`, `grep`, `go list` | 0.0102 · 6.0 | 0.0060 · 7.2 | **0.0053 · 6.6** | 48% menos | 13% menos |
| Flask: `git log --stat`, `grep`, `git diff --stat`, `pydoc`, `find` | 0.0089 · 6.2 | 0.0083 · 8.0 | **0.0054 · 6.0** | 40% menos | 35% menos |
| Commander: `find`, `git log --stat`, `jest`, `grep`, `ls` | 0.0101 · 6.0 | 0.0072 · 8.4 | **0.0046 · 6.0** | 55% menos | 36% menos |

**Cuando falla un comando largo**, cinco corridas por lado. La última cifra es cuántas respuestas fueron correctas. `--wrap` es una opción de `tersa install`.

| Tarea | Sin nada | rtk | tersa | tersa `--wrap` |
|---|---:|---:|---:|---:|
| Express: `npm test` | 0.0026 · 3.4 · 4/5 | 0.0025 · 3.2 · 3/5 | 0.0026 · 3.4 · 4/5 | **0.0010 · 2.0 · 5/5** |
| Cobra: `go test -v` | 0.0027 · 4.0 · 5/5 | 0.0012 · 2.4 · 5/5 | 0.0029 · 4.2 · 5/5 | **0.0010 · 2.0 · 5/5** |
| Zod: `tsc` | 0.0049 · 4.2 · 5/5 | 0.0059 · 4.8 · 5/5 | **0.0032 · 4.2 · 5/5** | 0.0043 · 4.4 · 5/5 |

Cuando Claude limita la salida por su cuenta, como hace seguido, no hay nada que acortar y [el costo no baja](BENCHMARKS.es.md#4-prueba-ab-real-en-claude-code) con ninguna herramienta.

**Tamaño de las salidas.** 12 salidas reales de comandos (npm, mocha, pytest, go, git, find, ls):

| | Caracteres que lee Claude | Datos clave conservados |
|---|---:|---:|
| Sin tersa (límites propios de Claude Code) | 96,757 | 8 de 21 |
| Hook | 52,185 (46% menos) | 10 de 21 |
| Hook y `--wrap` | 33,344 (66% menos) | 18 de 21 |
| `run` | 33,293 (66% menos) | 21 de 21 |

Cómo se midió y qué no demuestra: [Por qué tersa](COMPARISON.es.md) y [BENCHMARKS.es.md](BENCHMARKS.es.md).

## Dónde funciona

| Agente | Cómo | Comandos que fallan | Probado con |
|---|---|---|---|
| **Claude Code**: terminal, pestaña **Code** de la app de escritorio, VS Code y JetBrains | Acorta el resultado después de que corre el comando | Con `--wrap` | El programa real, con costo real |
| **Codex** | Envuelve los comandos largos de pruebas, builds, instalación y listados antes de que corran | Sí | El programa real, con un modelo simulado |
| **Gemini CLI** | Igual que Codex | Sí | El programa real, con un modelo simulado |
| **OpenCode** | Acorta el resultado después de que corre el comando | Sí | El programa real, con un modelo simulado |
| **Antigravity** | Acorta el resultado después de que corre el comando, y envuelve antes las pruebas y builds | Sí | El CLI real, con un modelo simulado. La app de escritorio, no |
| **Copilot CLI** | Acorta el resultado después de que corre el comando | Sí | El programa real, con un modelo simulado |
| **Cursor** | Envuelve, como en Codex | Sí | Solo su código: para correrlo hace falta una cuenta |

La primera vez que OpenCode encuentra un plugin, de tersa o de quien sea, descarga algunos paquetes: con una conexión lenta, ese arranque puede tardar minutos.

Un comando envuelto conserva tu línea: `cd web && npm test` corre como `cd web && tersa-wrap npm test`. La sigue leyendo el shell del agente, con la misma carpeta, variables y código de salida. tersa solo envuelve programas que conoce, y nunca uno con salida hacia un archivo, con pipe (salvo `| tail -40` o `| head -50`, donde solo pone el informe de los fallos en lugar de esas líneas), con un comando dentro de otro o con un nombre que sea función o alias de tu shell. Lo comprobamos en zsh, bash, sh, dash, ksh y tcsh; no en fish ni en nushell.

Funciona donde el agente corre en tu propia computadora, no en sesiones en la nube. Para un agente que no está en la lista, puedes escribir en su archivo de reglas: *corre las pruebas y los builds con `tersa run -- COMANDO`*.

## Instalar

Necesitas al menos uno de los agentes de arriba.

**macOS y Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.sh | sh
```

**Windows** (PowerShell)

```powershell
irm https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.ps1 | iex
```

**Con Go** (1.22 o más reciente)

```bash
go install github.com/SaulNapoles/tersa@latest
tersa install
```

El instalador baja el binario para tu sistema de la última versión publicada, revisa su SHA-256, lo pone en `~/.local/bin` (o `%LOCALAPPDATA%\Programs\tersa` en Windows) y corre `tersa install`, que agrega el hook a cada agente que encuentra. Si alguno necesita envolver comandos, también crea `tersa-wrap` a su lado: el mismo programa con un nombre que no puede hacer nada más. Conserva el resto de tu configuración y deja un respaldo junto a cada archivo que cambia (`….tersa.bak`).

Para ver qué cambiaría antes de tocar nada:

```bash
curl -fsSL https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.sh | sh -s -- --dry-run
```

¿Prefieres hacerlo a mano? Baja el binario de tu sistema en [Releases](https://github.com/SaulNapoles/tersa/releases), ponlo en tu `PATH` y corre `tersa install`.

### Revisar que quedó conectado

```bash
tersa doctor
```

Luego reinicia tu agente. Después de trabajar un rato, `tersa doctor` también dice cuándo llamó cada agente a tersa por última vez. En Claude Code, `/hooks` muestra el hook. **Codex** ignora los hooks nuevos hasta que confías en ellos: ábrelo, escribe `/hooks` y confía en tersa.

### Opciones

```bash
tersa install --agent codex,cursor   # solo estos agentes (o: --agent all)
tersa install --wrap             # Claude Code: acorta también las pruebas y builds que fallan
tersa install --no-wrap          # deshace lo anterior
tersa install --mcp              # Claude Code: también las herramientas MCP (unos 1,000 tokens por petición)
tersa install --no-mcp           # quita las herramientas MCP y deja el hook
tersa install --mcp --no-hook    # solo las herramientas MCP
tersa install --allow-readonly   # con --mcp: deja usar show y outline sin preguntar
tersa install --dry-run          # muestra los cambios y no toca nada
```

En Windows, pasa las opciones con una variable: `$env:TERSA_INSTALL_ARGS="--mcp"` antes de correr el instalador.

## Usar

No tienes que hacer nada: el hook trabaja solo. Si agregaste el servidor MCP, él le dice a Claude cuándo usar cada herramienta.

Desde tu terminal:

```bash
tersa cost                        # a dónde se va el costo de tus sesiones
tersa tune --window 200k          # compacta antes la conversación (deshacer: tersa tune --undo)
tersa stats                       # ahorro total y por proyecto
tersa stats --project webshop     # ahorro de un solo proyecto
tersa run -- npm test             # ver lo que vería Claude
algun-comando | tersa digest      # compactar cualquier texto
tersa show 1a2b3c4d -l 120-200    # leer parte de una salida guardada
tersa show 1a2b3c4d -g "Error"    # buscar en una salida guardada
tersa outline src/                # mapa de una carpeta
```

### A dónde se va tu costo

Cada petición vuelve a enviar toda la conversación, así que en sesiones largas casi todo el costo es releer, no la terminal. `tersa cost` lo mide con las transcripciones que Claude Code guarda en tu computadora; no se envía nada a ningún lado.

```
   59.8%  re-reading the conversation: 283k tokens per request on average, 62k of them before you type anything
   25.6%  adding to it (12.3% is writing it all again after a long break)
   14.6%  what Claude writes

Estimated cost if Claude Code compacted the conversation earlier, against its default (about 400k):
  at 300k  -10%
  at 200k  -15%
  at 150k  -1%
```

Son las cifras de las sesiones largas de una persona. El ahorro es una **estimación**, no una medición: las mismas peticiones, repetidas con una compactación más temprana, contando el resumen y cinco peticiones extra para volver a mirar cosas. Compactar cambia los mensajes viejos por un resumen, así que Claude puede olvidar detalles. Nada cambia hasta que corras `tersa tune`; entre tareas sin relación es mejor `/clear`.

### Ahorro por proyecto

`tersa stats` muestra el total de tu máquina y una línea por proyecto, del que más ahorró al que menos. Un proyecto es el repositorio de git donde corrió el comando (o su carpeta, si no hay repositorio). No hay que instalar nada en cada proyecto: una sola instalación los cubre todos. El ahorro se cuenta contra lo que habría mostrado el agente, no contra la salida completa: Claude Code, Codex y otros ya recortan las muy largas.

```
Total: 2 outputs · 78850 → 3027 chars (96% smaller) · ≈ 18955 tokens saved

By project:
  express  1 output · 45795 → 1470 chars (97% smaller) · ≈ 11081 tokens saved
  pyt      1 output · 33055 → 1557 chars (95% smaller) · ≈ 7874 tokens saved
```

El ahorro registrado antes de la versión 0.2.1 cuenta en el total como `(no project)`.

### Configuración

| Ajuste | Por defecto | Qué hace |
|---|---|---|
| `TERSA_HOOK_MIN` | `6000` | Las salidas más cortas (en caracteres) nunca pierden líneas; solo se quitan colores, barras de progreso y rutas repetidas. |
| `TERSA_HOOK_MAX` | `4000` | Tamaño de una salida compactada. Búsquedas: al menos 16,000. |
| `TERSA_DISABLE_HOOK` | sin valor | Ponlo en `1` para apagar el hook. |
| `TERSA_WRAP` | sin valor | `never`: no envuelve comandos antes de que corran, en ningún agente. `always`: con `--wrap`, lo hace en todos los modos de permisos de Claude Code. |
| `TERSA_SHELL` | automático | Shell para `run`/`run_batch`. Por defecto: bash en macOS/Linux, Git Bash en Windows, PowerShell si no hay Git Bash. |
| `TERSA_HOME` | carpeta de caché del sistema | Dónde se guardan las salidas y las estadísticas. |
| `# tersa:raw` | | Pon este comentario en un comando para recibir su salida sin cambios. |

Las salidas guardadas viven en la carpeta de caché del sistema (`~/Library/Caches/tersa` en macOS, `~/.cache/tersa` en Linux, `%LOCALAPPDATA%\tersa` en Windows) y se borran a las 48 horas.

### Permisos

- **El hook en Claude Code, Copilot CLI y OpenCode** actúa después de que corrió el comando, así que el comando que apruebas es el que corre, y tus reglas de permisos y el sandbox funcionan como siempre.
- **`--wrap` en Claude Code** cambia el comando, y Claude Code revisa sus reglas con el texto nuevo. Por eso tersa solo lo hace en los modos que no preguntan por cada comando (`auto` y `bypassPermissions`), y nunca con un programa que mencione alguna de tus reglas, como `Bash(npm install *)`. En modo `auto`, Claude Code todavía puede rechazar una vez un comando cambiado; Claude entonces lo repite.
- **Codex, Gemini CLI, Cursor y Antigravity** también reciben el comando cambiado, y ahí no se envuelve un programa que mencione alguna de tus reglas. En los tres últimos, si permites programas uno por uno, como `npm`, permite también `tersa-wrap` y tersa los envolverá. Un hook no puede ver las reglas que se dan en la línea de comandos (`--disallowedTools`): ponlas en el archivo de configuración.
- **`tersa-wrap`** solo corre las pruebas, builds, instalaciones y listados de la lista de tersa, así que un "permitir siempre" para él no permite `tersa run`. No es una barrera de seguridad: una prueba o un build puede correr cualquier código de tu proyecto.
- **Herramientas MCP:** `show` y `outline` solo leen. `run` y `run_batch` ejecutan comandos, así que Claude Code pregunta antes. Permitir `mcp__tersa__run` para siempre es como permitir cualquier comando.

## Quitarlo

```bash
tersa uninstall
```

Esto quita los hooks y `tersa-wrap`. Luego borra el binario (`~/.local/bin/tersa`, o toda la carpeta `%LOCALAPPDATA%\Programs\tersa` en Windows, donde `tersa-wrap.exe` se queda hasta entonces) y la carpeta de caché de arriba.

## Comparación

| | [rtk](https://github.com/rtk-ai/rtk) 1.4.0 | [fastsh](https://github.com/QwinkleTee/fastsh) 2.0.3 | tersa |
|---|---|---|---|
| Sistemas | macOS, Linux, Windows | Windows | macOS, Linux, Windows |
| Agentes | 18 | 24 | 7 |
| Qué comandos acorta | Más de 100 con filtro propio | Cualquiera que pase por sus herramientas | Cualquiera; en Codex, Gemini CLI y Cursor, pruebas, compilaciones, instalaciones y listados |
| Agregado a cada petición | unos 115 tokens | unos 725 tokens | 0 |
| En Claude Code, el comando que apruebas es el que corre | No, corre `rtk …` | No, usa sus propias herramientas | Sí (con `--wrap`, no) |
| Salidas pequeñas (`git status`) | También las acorta | — | No las toca |
| Velocidad | La del comando | Mucho más rápido en Windows | La del comando |

[**Por qué tersa**](COMPARISON.es.md) tiene las pruebas detrás de esta tabla, cómo repetirlas y cuándo te conviene otra herramienta.

Usa uno, no dos: con rtk y tersa juntos, los resultados se pueden recortar dos veces. `tersa doctor` lo avisa.

## Límites conocidos

- Claude Code no deja que un hook reemplace la salida de un comando que **falló** (exit distinto de 0). Esos resultados llegan sin cambios, salvo que instales con `--wrap`. En nuestras pruebas Claude notó el recorte y volvió a correr el comando, que cuesta más.
- Un comando envuelto no imprime nada hasta que termina, así que no ves su avance.
- Sin probar todavía: Cursor con una cuenta real, las apps de escritorio de Antigravity y Cursor, y una computadora real con Windows. Si algo falla ahí, el agente trabaja como si tersa no estuviera instalado; por favor abre un issue.
- Tus propios scripts (`python3 app.py`) nunca se envuelven, porque tersa no puede saber qué hacen ni si terminan. En los agentes donde envuelve, su salida queda como está.
- **No siempre ahorra.** Cuando Claude limita su propia salida con `| tail`, hay poco que acortar: solo las pruebas y compilaciones que tersa envuelve siguen dando el informe de sus fallos. Además, la terminal es una parte pequeña del costo de una sesión larga: mira `tersa cost`.
- Se quitan líneas del medio. Las importantes se conservan por patrones; lo demás se puede leer con `tersa show`.
- De la documentación larga solo queda un esquema, sin las explicaciones. Para leer sobre una función, el agente tiene que pedirla (`go doc strings.Cut`): en nuestra tarea de Go lo hizo en tres de cinco corridas.
- En Windows sin Git for Windows, los comandos corren en PowerShell y las variables no se conservan entre llamadas (el directorio sí).

## Contribuir

Los issues y pull requests son bienvenidos. Mira [CONTRIBUTING.es.md](CONTRIBUTING.es.md).

## Licencia

[MIT](LICENSE)
