# Cambios

[Read in English](CHANGELOG.md)

tersa sigue el [versionado semántico](https://semver.org/lang/es/) (SemVer). [Cuándo sube cada número](CONTRIBUTING.es.md#números-de-versión).

## 0.7.1

- La primera versión que se puede descargar. Hace lo mismo que la 0.7.0, que estuvo publicada unas horas el 30 de diciembre de 2026 y se retiró al volver a crear el repositorio.
- Las plantillas de issues y pull requests hablan de cualquier agente, y la página para abrir un issue tiene un enlace para reportar en privado los problemas de seguridad.

## 0.7.0

- **`tersa show` avisa cuando falta algo.** Se detiene a los 12,000 caracteres, y en una tubería nadie lo veía: Claude contó paquetes con `tersa show ID | awk …` y dio un número equivocado. Ahora un aviso por stderr dice cuántos caracteres faltan y cómo pedir todo.
- **`tersa show ID --all`** imprime la salida completa, sin límite, encabezado ni números de línea, para contarla o filtrarla. La nota que deja el hook lo sugiere, y por eso mide de 32 a 37 caracteres más.
- tersa ahora dice que sigue el versionado semántico, y `CONTRIBUTING.es.md` explica cuándo sube cada número. Una prueba revisa que `tersa version` sea la última de este archivo.
- `bench/ab.sh` tiene un segundo escenario, con comandos largos que terminan sin error, que es lo que el hook puede acortar. Reporta cada escenario por separado y cuántas salidas recortó tersa, y una corrida que falla ya no detiene el script. `BENCHMARKS.es.md` explica que el hook no recorta los comandos que terminan con error.
- **Corregido: `irm … | iex` fallaba en Windows** antes de descargar nada ("Cannot bind argument to parameter 'Path'"), y más adelante en un Windows PowerShell abierto desde PowerShell 7.
- **Los instaladores no instalan lo que no pueden verificar.** Si `SHA256SUMS` no tenía una línea para el binario, lo instalaban sin revisarlo. Además, `curl … | sh` usaba un `dist/tersa-…` de la carpeta actual si lo había; ahora eso solo lo hace un `install.sh` que se corre desde una copia del repositorio.
- **Corregido: con el disco lleno, tersa recortaba una salida y remitía a una copia incompleta.** Ahora, sin una copia completa, el hook deja la salida como estaba.
- **Las salidas viejas sí se borran.** En el hook, tersa podía terminar antes de borrar lo que tenía más de 48 horas. También se borran las variables que deja el servidor MCP cuando lo matan.
- **Los archivos de configuración se reemplazan en un solo paso,** así que una computadora que se apaga a la mitad no deja medio archivo. Los enlaces y los permisos quedan como estaban. Ya no se acepta un archivo de configuración con algo después de la llave que lo cierra: esa parte se perdía.
- **`npm ls` llega con sus paquetes contados**: los distintos, las copias instaladas y las entradas de todo el árbol. Contarlos a partir del dibujo salió mal en 4 de 15 sesiones medidas; ahora 15 de 15 fueron correctas en la misma tarea. [Cómo se midió](BENCHMARKS.es.md).
- Un `git log` largo avisa cuando recorta el commit más nuevo y dice cuántos archivos tocó. Antes faltaba, sin decir nada, todo lo que había después de su línea 15.
- **Cuando dos programas comparten una salida, el resumen ya no esconde a uno.** `mypy . ; go test ./...`, un `make check` o un script de npm con un linter antes de las pruebas podían perder los errores del linter bajo un texto que decía "informe completo" o "todo lo que reportaron las que fallaron". Ahora se quedan, o tersa dice cuántas líneas parecen errores, o recorta la salida con marcas. Una prueba revisa todas las parejas de 14 tipos de salida.
- **tersa nunca dice "The tests passed" si sabe que el comando falló.** Jest hace eso cuando la cobertura no llega a su umbral. El hook de Claude Code no recibe el código de salida, así que ahí tersa conserva la línea del umbral.
- **Las pruebas fallidas se agrupan solo si todo su error es igual,** con lo esperado y lo recibido. Antes, todos los `toBe` de Jest eran un solo error. Si no caben, se juntan las que solo cambian en números, y lo dice. Las líneas `FAIL archivo` de Jest ya no cuentan como fallos: 30 se reportaban como 60.
- `git log` seguido de otro comando, o con `--name-only`, ya no pierde lo que no es un commit.
- Los números de las líneas omitidas de stderr son los de la salida guardada, para `tersa show ID -l`.
- En Windows, la nota bajo un comando envuelto nombra a `tersa`, no a `tersa-wrap`, que no puede mostrar nada.
- `install.ps1` deja las variables de tu PATH, como `%USERPROFILE%`, tal como las escribiste.
- **`tersa uninstall` borra las salidas guardadas,** que pueden contener secretos, cuando ningún agente usa ya tersa. Antes se quedaban para siempre. Tu ahorro (`usage.log`) se queda, y dice dónde.
- Los archivos de cada versión tienen una atestación de GitHub, que demuestra qué flujo y qué commit los compiló. [Cómo revisarla](SECURITY.es.md).
- `tersa uninstall` ya no toma por suyo el hook de otra herramienta porque una carpeta de su ruta se llame `tersa`.
- En Copilot CLI, un resultado marcado como fallo conserva esa marca cuando tersa lo acorta.
- Un error de tersa en una petición MCP ya no detiene el servidor.
- Los binarios de cada versión se compilan con el Go actual, después de que las pruebas pasen en Linux, macOS y Windows, y solo si la etiqueta es la versión del programa.

## 0.6.0

- **Más barato que 0.5.0 en las mismas tareas.** Las sesiones con salidas largas en Claude Code cuestan de 40% a 63% menos que sin tersa (de 34% a 51% con 0.5.0), y de 13% a 43% menos que con rtk 1.4.0. [Cómo se midió](COMPARISON.es.md).
- **Probado en seis agentes reales.** Antigravity CLI y Copilot CLI se suman a Claude Code, Codex, Gemini CLI y OpenCode, y los dos necesitaron arreglos: entregan las salidas largas en un archivo, y ahora tersa lo lee completo. Cursor solo se comprobó contra su código.
- **Comandos que tardan.** Antigravity manda a segundo plano lo que tarda más de diez segundos, y su salida llega en un mensaje que ningún hook puede cambiar. Ahora ahí las pruebas y compilaciones se envuelven antes de que corran: 11,300 caracteres sin el fallo quedan en 1,400 con él. En Copilot CLI, tersa también acorta lo que el agente lee después de un comando así.
- **Un comando envuelto conserva tu línea.** `cd web && npm test` ahora queda `cd web && tersa-wrap npm test`: el shell del agente sigue leyendo comillas, variables, comodines, `&&` y códigos de salida. Antes, un programa que era una función o un alias de tu shell, como `rg` en Claude Code, terminaba en "command not found". Ahora esos se dejan como están.
- **`tersa-wrap`**, un segundo nombre que `tersa install` crea junto a tersa. Solo puede correr las pruebas, compilaciones, instalaciones y listados de la lista de tersa, así que puedes permitirlo sin permitir `tersa run`.
- **Errores de compiladores y linters** (tsc, ESLint, mypy, ruff, clang, gcc, Go, MSBuild): cada mensaje una sola vez, con todos los lugares donde ocurre. 48,000 caracteres de `tsc` quedan en 4,400, con las 386 posiciones.
- **Las listas largas de archivos** (`find`, `git ls-files`, `rg --files`, `ls -la`) conservan todos los nombres, por carpeta. Cuando no caben, se listan las carpetas pequeñas y las grandes solo dicen cuántos archivos tienen: 330,000 caracteres de `find . -type f` en Express quedan en 3,600, con todo el proyecto menos su `node_modules`. Antes se recortaba el medio. También funciona con `ls -R` y con `ls -la` de varias carpetas.
- **Las búsquedas que encuentran mucho** (`grep`, `rg`, `git grep`) conservan todos los resultados con su archivo y línea, y menos texto de cada uno: 25,700 caracteres con 391 resultados quedan en 12,900 con todos. Antes faltaban 124 y Claude volvía a buscar. Si ni así caben, tersa dice cuántos hay en cada archivo. Lo que una búsqueda encuentra en logs guardados ya no se confunde con un informe de pruebas fallidas.
- **La documentación larga** (`man`, `go doc`, `pydoc`, `--help`) queda en un esquema con sus títulos, funciones y opciones, en vez de un texto con huecos: `pydoc argparse` pasa de 29,900 caracteres a 7,500, con todas las clases, funciones y argumentos.
- **Las pruebas y compilaciones que terminan en `| tail -40`** o `| head -50`, como suelen escribirlas los agentes: donde tersa envuelve comandos, el agente recibe el informe de los fallos aunque quedaran fuera de esas líneas. Si no hay informe, la salida queda como estaba.
- **Muchas pruebas fallidas a la vez** se agrupan por error: cientos de pruebas que fallan por una causa ya no esconden la que falla por otra.
- Informes de pruebas fallidas también para `cargo test`, para `go test` sin `-v` y para salidas desde 1,500 caracteres.
- **Solo agentes que de verdad están.** `tersa install` ya no toma una carpeta vacía por un agente instalado.
- **Se respetan tus reglas en otros agentes:** un programa que mencione una regla de Codex, Gemini CLI, Cursor o Antigravity no se envuelve.
- No se envuelven comandos que nunca terminan (`npm run test:watch`) ni los que cambian algo fuera de tu proyecto (deploy, publish, migrate).
- `tersa doctor` dice cuándo llamó cada agente a tersa por última vez, para distinguir un hook que funciona de uno que se ignora.
- `tersa stats` compara con lo que habría mostrado el propio agente, que ya viene recortado cuando la salida es muy larga. Las cifras nuevas son menores y más cercanas a la realidad. También cuenta lo ahorrado dentro de un sandbox, como el de Codex, que antes faltaba.
- Las salidas largas tardan la cuarta parte: 0.2 segundos para 600,000 caracteres.
- Con Gemini CLI, un comando envuelto que tarda mucho ya no parece atascado.
- En un sandbox donde no se puede guardar nada, los informes completos también se acortan.
- `tersa uninstall` también llega a los agentes que ya no están o que se configuraron por nombre, y no deja archivos vacíos. En Windows, donde `tersa-wrap.exe` no se puede borrar mientras tersa corre, lo dice.
- Corregido en Windows: un comando envuelto se imprimía completo en vez de acortarse.
- Si falla el propio tersa, tu agente recibe la salida tal como era.
- Corregido: `tersa run -- grep "a b" archivo` perdía las comillas.

## 0.5.0

- **Funciona con otros agentes**, no solo con Claude Code: Codex, Antigravity, Cursor, Gemini CLI, Copilot CLI y OpenCode. `tersa install` configura los que encuentra; con `--agent codex,cursor` eliges. Codex, Gemini CLI y OpenCode se probaron con los programas reales (`bench/agents.sh`); Antigravity, Cursor y Copilot CLI siguen su documentación y todavía no se han ejecutado.
- **Pruebas y compilaciones que fallan en Claude Code**, con `tersa install --wrap` (opcional). Claude Code no permite reemplazar la salida de un comando que falla, así que tersa envuelve los comandos conocidos de pruebas, compilación e instalación antes de que corran. Solo actúa en los modos que no preguntan por cada comando, y nunca con un programa que mencione alguna de tus reglas de permisos.
- **Reconoce los informes de pruebas fallidas** (Go, Mocha, Jest, Vitest, `node --test`, pytest, unittest, RSpec, PHPUnit) y deja solo los fallos y los totales. Una corrida de Mocha de 71,000 caracteres queda en 478, y un `go test -v` de 51,000 en 250.
- **Las corridas donde pasan todas las pruebas** quedan en los totales, las pruebas omitidas y las advertencias: 11,600 caracteres de `go test -v` quedan en 170.
- **Un `git log` largo** conserva todos los commits que quepan, uno por línea, después del más reciente completo. Antes se recortaba el medio.
- Los resultados de una búsqueda se agrupan por archivo siempre que con eso quepan, sin omitir nada.
- `tersa cost` muestra qué llena el inicio de tus sesiones: conectores, skills, agentes y archivos CLAUDE.md.
- El hook deja intactas las salidas de menos de 6,000 caracteres (antes 4,000), descarta los recortes que ahorran menos de 1,500 y recorta menos las búsquedas (hasta 16,000 caracteres): volver a mirar cuesta más.
- El hook entiende más comandos que leen texto: `sed -n … | cut …`, ciclos con `cat`, `gh pr diff`, scripts escritos en la misma línea, `--help`.
- Las salidas guardadas van a la carpeta temporal cuando no se puede escribir en la caché, como en el sandbox de Codex.
- Pruebas nuevas: tests que fallan (`bench/ab-fail.sh`), otros agentes (`bench/agents.sh`) y fastsh (`bench/fastsh.py`). La comparación con rtk usa su versión 1.4.0. Página nueva: [por qué tersa](COMPARISON.es.md).

## 0.4.0

- **`tersa install` solo agrega el hook.** Las herramientas MCP agregan unos 1,000 tokens a cada petición y no bajaron el costo en nuestras pruebas, así que ahora son opcionales (`--mcp`). Si ya las tienes, `tersa install --no-mcp` las quita.
- Nuevo `tersa cost`: a dónde se va el costo de tus sesiones, según tus transcripciones locales, y una estimación de cuánto ahorraría compactar antes.
- Nuevo `tersa tune`: ajusta `autoCompactWindow` de Claude Code (`--undo`, `--dry-run`).
- Los árboles (`npm ls`, `cargo tree`, `tree`) conservan sus primeros niveles y cuentan lo que hay debajo, en vez de perder el medio.
- Las salidas demasiado cortas para recortarse también pierden colores, barras de progreso y rutas repetidas, cuando eso quita al menos 15%.
- Marcas de recorte y pie más cortos, con un comando `tersa show` que sirve sin el servidor MCP.
- `tersa run` elige su presupuesto según el comando, como la herramienta MCP.
- Corregido: `tersa install` podía borrar campos que no conocía en los hooks de otras herramientas.
- Nueva prueba de costo real con salidas largas (`bench/ab-long.sh`): 55% y 29% menos que Claude Code solo. `bench/ab.sh` ahora prueba solo el hook (`MCP=1` para las herramientas, `RTK=1` para rtk).

## 0.3.0

- El hook ya no recorta el texto que Claude pidió leer (`cat`, `sed -n`, `head`, `git diff`, `git show`…). Los logs se siguen compactando.
- Corregido: en salidas de más de 30,000 caracteres el hook solo veía la primera parte, así que se perdían los errores posteriores y el final, y la copia "completa" estaba incompleta. Ahora lee la salida entera que guarda Claude Code.
- Las búsquedas se agrupan por archivo y las rutas por carpeta, sin perder ninguna. Las búsquedas tienen un presupuesto mayor.
- Las series de pruebas que pasan se reducen a la primera, un conteo y la última.
- `run` y `run_batch` eligen su presupuesto según el comando.
- Los textos de las herramientas MCP son una cuarta parte más cortos; se envían en cada petición.
- `tersa doctor` avisa si rtk o fastsh también tienen un hook en Bash.
- Mediciones rehechas con los límites actuales de Claude Code. Las cifras anteriores exageraban el ahorro. Nueva comparación lado a lado con rtk (`bench/compare.sh`).

## 0.2.1

- `tersa stats` muestra el total y el ahorro por proyecto (repositorio de git o carpeta), del que más ahorró al que menos.
- `tersa stats --project NOMBRE` muestra un solo proyecto.

## 0.2.0

Primera versión pública.

- Hook `PostToolUse` de Bash que compacta salidas grandes y guarda la copia completa.
- Servidor MCP con `run`, `run_batch`, `show` y `outline`.
- macOS (Intel y Apple silicon), Linux y Windows (Git Bash, o PowerShell si no hay Git Bash).
- Instaladores de una línea con verificación de checksum, `tersa install`, `tersa uninstall`, `tersa doctor`, `tersa stats`.
- Corpus de medición y prueba A/B para Claude Code.
