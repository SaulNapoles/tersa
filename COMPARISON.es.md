# Por qué tersa

[Read in English](COMPARISON.md)

[rtk](https://github.com/rtk-ai/rtk), [fastsh](https://github.com/QwinkleTee/fastsh) y tersa buscan lo mismo: que tu agente de programación gaste menos tokens en lo que imprimen los comandos. Esta página dice qué herramientas probamos, con qué, y qué salió exactamente.

La escribe el autor de tersa, así que no la creas sin más: cada tabla dice qué script la produce, y hay una sección sobre [cuándo te conviene otra herramienta](#cuándo-te-conviene-otra-herramienta).

## En corto

- **Las sesiones con salidas largas cuestan de 40% a 63% menos con tersa que sin nada, y de 18% a 42% menos que con rtk.** Son cuatro tareas reales en Claude Code, cinco corridas cada una, con todas las respuestas correctas.
- **Cuando falla un comando largo, de 17% a 64% menos que sin nada** (con `tersa install --wrap`). Contra rtk: 58% menos con `npm test`, 28% menos con `tsc` y lo mismo con `go test -v`.
- **En seis agentes, tersa siempre entregó los datos que el agente necesitaba** de un comando que falla: 13 de 13. Sin nada, cinco de los seis pierden alguno.
- **fastsh puede dejar las salidas tan cortas como tersa,** pero solo corre en Windows, agrega sus herramientas a cada petición y perdió 4 de 21 datos, contra 3 de tersa con `--wrap` y ninguno con `tersa run`.
- **Si nada imprime mucho, ninguna herramienta ahorra.**

## Qué se probó

Todo corrió el 1 de enero de 2027, con la versión más reciente de cada programa, en una Mac Intel. La excepción es la prueba en seis agentes: es del 23 de diciembre de 2026, con tersa 0.6.0, y no la hemos repetido.

| Herramienta | Versión | Cómo funciona |
|---|---|---|
| **tersa** | 0.7.1 | Un hook de tu agente: acorta el resultado, o envuelve los comandos conocidos antes de que corran |
| **rtk** | 1.4.0 | Un hook que reescribe los comandos conocidos antes de que corran, con un filtro para cada uno |
| **fastsh** | 2.0.3 | Un servidor MCP para Windows, con sus propias herramientas de terminal |
| **Nada** | | Cada agente, con los límites que ya tiene |

| Prueba | Contra | Qué mide | Script |
|---|---|---|---|
| Sesiones con salidas largas, en 4 proyectos | Nada, rtk | Costo real, turnos, respuestas correctas | [`ab-long.sh`](bench/ab-long.sh) |
| Sesiones donde falla un comando largo, en 3 proyectos | Nada, rtk | Costo real, turnos, respuestas correctas | [`ab-fail.sh`](bench/ab-fail.sh) |
| 19 comandos corridos en vivo | Nada, rtk | Caracteres y datos clave | [`compare.sh`](bench/compare.sh) |
| 12 salidas grabadas | Nada, fastsh | Caracteres y datos clave | `tersa measure`, [`fastsh.py`](bench/fastsh.py) |
| 6 comandos en 6 agentes, y uno que tarda en 2 | Nada, rtk | Caracteres y datos clave | [`agents.sh`](bench/agents.sh) |

Los seis agentes son los programas reales: Claude Code 2.1.357, Codex 0.180.0, Gemini CLI 0.74.1, OpenCode 1.19.6, Antigravity CLI 1.6.3 y Copilot CLI 1.0.129. Los **datos clave** son lo que el agente necesita de una salida: la prueba que falló, el error, archivo y línea, los totales.

## 1. Lo que cuesta una sesión real

Claude Code (modelo haiku) recibe la misma tarea con cada herramienta, instalada como lo hace su propio instalador, y reporta cuánto costó. Promedio en USD · turnos.

**Salidas largas:** correr cinco comandos y contestar cinco preguntas sobre ellos. Cinco corridas por lado.

| Tarea | Sin nada | rtk | tersa | tersa contra nada | tersa contra rtk |
|---|---:|---:|---:|---:|---:|
| Express: `git log`, `npm ls`, `grep`, `ls`, `find` | 0.0112 · 6.0 | 0.0071 · 7.4 | **0.0041 · 6.0** | 63% menos | 42% menos |
| Go: `go test -v`, `go doc`, `ls`, `grep`, `go list` | 0.0092 · 7.0 | 0.0061 · 7.0 | **0.0050 · 7.4** | 46% menos | 18% menos |
| Flask: `git log --stat`, `grep`, `git diff --stat`, `pydoc`, `find` | 0.0090 · 6.0 | 0.0084 · 8.0 | **0.0054 · 6.0** | 40% menos | 36% menos |
| Commander: `find`, `git log --stat`, `jest`, `grep`, `ls` | 0.0105 · 6.0 | 0.0070 · 7.8 | **0.0043 · 6.0** | 59% menos | 39% menos |

- **Lo que cuesta es volver a mirar.** Con rtk, Claude corrió de uno a tres comandos más en cada corrida para encontrar algo que rtk había quitado: el nombre de un archivo, un tamaño exacto, si existe una carpeta. Con tersa solo pasó en Go. Ahí Claude tuvo que buscar en qué archivo está una prueba, igual que sin nada, y en tres de cinco corridas volvió a leer qué devuelve `strings.Cut`: el esquema que tersa deja de `go doc` no lo dice. En las otras dos lo respondió de memoria, y lo dijo.
- **Qué tarea es justa.** Los comandos y preguntas de Commander se escribieron antes de ver qué hacía cada herramienta con ellos, y se midió antes de cambiar nada por esa tarea: 0.0101 sin nada, 0.0068 con rtk y 0.0050 con tersa (50% y 26% menos). Después arreglamos lo que Claude había tenido que buscar otra vez, y la tabla muestra la versión actual. Los otros tres proyectos ya se habían usado para mejorar tersa.

**Un comando largo que falla:** decir qué prueba falla, dónde y por qué; en Zod, qué archivos rompió un campo renombrado y qué errores tienen otra causa. 5 corridas por lado; la última cifra es cuántas respuestas fueron correctas.

| Tarea | Sin nada | rtk | tersa | tersa `--wrap` |
|---|---:|---:|---:|---:|
| Express: `npm test` | 0.0028 · 4.4 · 5/5 | 0.0024 · 3.2 · 2/5 | 0.0024 · 3.2 · 1/5 | **0.0010 · 2.0 · 5/5** |
| Cobra: `go test -v` | 0.0026 · 3.8 · 5/5 | **0.0010 · 2.0 · 5/5** | 0.0026 · 4.2 · 5/5 | **0.0010 · 2.0 · 5/5** |
| Zod: `tsc` | 0.0041 · 4.8 · 5/5 | 0.0047 · 5.6 · 5/5 | 0.0045 · 4.6 · 5/5 | **0.0034 · 3.6 · 5/5** |

- **Con `--wrap`, el comando corrió una sola vez en las 15 corridas.** Sin nada, Claude lo corrió 32 veces, entero o en parte, y con rtk 25, porque la primera vez no vio lo que buscaba.
- **Sin ayuda, a veces no encuentra el fallo.** Claude Code corta un comando que falla a 10,000 caracteres, y lo que pasa de los primeros 30,000 nunca llega. En Express ahí estaba el error. rtk deja `npm test` como está y el hook no puede actuar, así que en las tres primeras columnas Claude leyó exactamente el mismo texto: 8 de esas 15 respuestas fueron correctas, y cómo se reparten es azar. En las otras 7 se rindió, nombró otra prueba o confundió el valor esperado con el real. Rendirse sale más barato, lo que baja esos promedios.
- **Un hook que actúa después no lo arregla:** Claude Code no le permite cambiar la salida de un comando que falló, y por eso existe `--wrap`. El hook solo actuó en una de estas 15 corridas, en Zod, porque Claude terminó su línea con `; echo "EXIT:$?"`. Cualquier otra diferencia entre "Sin nada" y "tersa" es azar.
- **Con Go, rtk y tersa quedan iguales:** los dos dejan el fallo en menos de 300 caracteres. En una tanda anterior, casi con la misma versión de tersa, la más barata por la misma diferencia fue rtk.
- **En Zod las dos columnas de tersa reciben el mismo texto.** Lo que cambia es cuánto código leyó Claude después para explicar los errores.

## 2. En seis agentes

Medido con tersa 0.6.0 el 23 de diciembre de 2026. Los programas reales corren cada comando contra un modelo simulado que registra lo que recibe, así que es gratis y no necesita cuenta. Total de cuatro comandos que fallan: `go test -v` y `go test` en Cobra, `npm test` en Express y `tsc` en Zod. Caracteres · datos clave:

| Agente | Sin nada | rtk | tersa |
|---|---:|---:|---:|
| Claude Code (`--wrap`) | 37,261 · 8/13 | 20,524 · 11/13 | **5,612 · 13/13** |
| Codex | 37,513 · 10/13 | 20,696 · 13/13 | **5,983 · 13/13** |
| Gemini CLI | 112,583 · 10/13 | 64,697 · 13/13 | **6,365 · 13/13** |
| OpenCode | 129,977 · 13/13 | 71,875 · 13/13 | **5,621 · 13/13** |
| Antigravity | 40,293 · 10/13 | 22,332 · 13/13 | **7,606 · 13/13** |
| Copilot CLI | 10,307 · 5/13 | 2,584 · 8/13 | **5,724 · 13/13** |

- **Con Go, rtk es algo más corta** y conserva lo mismo. Deja `npm test` y `tsc` casi como están: ahí está la diferencia.
- **Sin nada, Claude Code, Codex, Gemini CLI, Antigravity y Copilot CLI pierden datos,** porque cortan la salida justo donde estaba el error. OpenCode los entrega todos, pero con hasta 129,977 caracteres.
- Sin `--wrap`, tersa no cambia nada de esto en Claude Code: no permite que un hook toque la salida de un comando que falló.

**Comandos que tardan.** Antigravity manda a segundo plano lo que tarda más de 10 segundos, y Copilot CLI lo que tarda más de 30 si el modelo no pide esperar más. Entregan la salida después por otra vía. Con un `make` que imprime un `go test -v` fallido pasado ese tiempo:

| Agente | Tarda | Sin nada | rtk | tersa |
|---|---:|---:|---:|---:|
| Antigravity | 14 s | 11,252 · 0/3 | 3,159 · 0/3 | **1,445 · 3/3** |
| Copilot CLI | 34 s | 1,334 · 0/3 | 2,295 · 0/3 | **624 · 3/3** |

Aquí rtk solo ve `make`. Si el agente corre `go test` directamente, rtk también conserva el fallo.

Comando por comando: [BENCHMARKS.es.md](BENCHMARKS.es.md#7-otros-agentes).

## 3. Qué sobrevive al recorte

Una salida corta no sirve si perdió el error: el agente vuelve a correr el comando, y un turno extra cuesta más que los caracteres ahorrados.

**Contra rtk**, 19 comandos corridos en vivo sobre copias de Express, Cobra y Zod:

| | Sin nada | rtk | tersa | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|
| Caracteres que lee Claude | 203,359 | 125,826 | 125,994 | 84,932 | 78,258 |
| Datos clave conservados, de 47 | 37 | 34 | 37 | 44 | 47 |

Comando por comando, y dónde rtk es más corta: [BENCHMARKS.es.md](BENCHMARKS.es.md#3-lado-a-lado-con-rtk).

**Contra fastsh**, 12 salidas grabadas. fastsh solo corre en Windows, así que un programa pequeño imprime el texto grabado y fastsh lo acorta, bajo Wine:

| | Sin nada | fastsh, como se instala | fastsh `compact`, 8,000 bytes | fastsh `compact`, 4,000 bytes | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|---:|
| Caracteres | 96,757 | 147,846 | 58,564 | 32,700 | 33,722 | 33,353 |
| Datos clave, de 21 | 8 | 17 | 17 | 17 | 18 | 21 |

Con `compact` y un límite de 4,000 bytes, fastsh es tan corta como tersa. Lo que pierde es el nombre de la prueba que falló en Express, los totales y una advertencia de un log largo. Con pytest es tan buena como tersa, y en ese log queda mejor que `--wrap`, que nunca toca tus propios programas. Salida por salida: [BENCHMARKS.es.md](BENCHMARKS.es.md#8-fastsh-con-las-salidas-grabadas).

## 4. Qué agrega cada una a cada petición

Lo que una herramienta agrega al prompt se paga en cada petición, también cuando no acorta nada.

| | Agregado a cada petición |
|---|---:|
| tersa | 0 |
| rtk | unos 115 tokens (su `RTK.md`) |
| fastsh | unos 725 tokens (cifra de su autor, por sus tres herramientas) |

## 5. Diferencias que un número no muestra

| | rtk | fastsh | tersa |
|---|---|---|---|
| Sistemas | macOS, Linux, Windows | Windows | macOS, Linux, Windows |
| Agentes | 18 | 24 | 7 |
| Qué comandos acorta | Los que tienen filtro propio, más de 100 | Cualquiera que pase por sus herramientas | Cualquiera donde el agente deja que un hook cambie el resultado; en Codex, Gemini CLI y Cursor, pruebas, compilaciones, instalaciones y listados |
| En Claude Code, el comando que apruebas es el que corre | No, corre `rtk …` | No, pasa por sus propias herramientas MCP | Sí (con `--wrap`, no) |
| Texto que el agente pidió leer (`cat`, `sed -n`, `git diff`) | Acorta `git diff` | Lo corta en su límite de tamaño | Lo deja como está |
| Errores de compilación (`tsc`, 181 en Zod) | Todos, y un conteo por código | Los corta en su límite de tamaño | Cada mensaje una vez, con sus lugares |
| Muchas pruebas que fallan a la vez | Una por una | Principio y final | Agrupadas por error |
| Guarda la salida completa | Sí | Sí | Sí, 48 horas |
| Muestra a dónde se va el resto de tu gasto | Lo que ahorró | — | Sí, `tersa cost` (Claude Code) |
| Licencia | Apache-2.0, con partes BUSL-1.1 | MIT | MIT |

**Terminales.** Un comando envuelto por tersa dio la misma salida y el mismo código que sin ella en zsh, bash, sh, dash, ksh y tcsh, y Ctrl-C lo detiene. fish y nushell no se probaron.

## Cuándo te conviene otra herramienta

- **Usas Windows y esperas mucho a la terminal: fastsh.** Reemplaza el shell con sus propios comandos rápidos; su autor midió 31% menos tiempo en trabajos por lotes. tersa no acelera nada.
- **Usas un agente que tersa no soporta**, como Windsurf, Cline o Kilo Code: rtk o fastsh.
- **Casi todos tus comandos son cortos** (`git status`, `eslint`, `ls`): rtk también los acorta. tersa no toca nada de menos de 6,000 caracteres (12,000 en documentación), salvo los informes de pruebas que fallan y los errores de compilación.
- **Corres sobre todo pruebas de Go:** el informe de rtk es unos caracteres más corto que el de tersa, con los mismos datos.
- **Quieres más que la salida de los comandos:** rtk tiene un proxy y "pipelines" que también acortan otras herramientas y mandan las lecturas grandes a un modelo más barato. No los hemos medido.

## Lo que estas pruebas no demuestran

- **No son tu día promedio.** Fuerzan salidas largas. En una tarea donde Claude limitó su propia salida con `| tail`, [ninguna herramienta ahorró](BENCHMARKS.es.md#4-prueba-ab-real-en-claude-code), y [JetBrains](https://blog.jetbrains.com/ai/2026/07/rtk-claude-code-token-savings/) no encontró ahorro con un rtk anterior (0.43) en 80 tareas reales. La salida de los comandos suele ser una parte pequeña de una sesión larga: `tersa cost` te dice la tuya.
- **Son pequeñas.** Cinco o seis corridas por lado dan una dirección, no una cifra exacta.
- **Nosotros elegimos los comandos y los datos.** Están en [`bench/`](bench); propón otros en un issue.
- **Un modelo y una computadora.** El costo real solo se midió en Claude Code con haiku. En los otros cinco agentes medimos tamaño y datos, no costo.
- **Sin probar:** Cursor, cuyo CLI pide una cuenta (el hook de tersa solo se revisó contra su código); las apps de escritorio de Cursor y Antigravity; y una computadora con Windows de verdad. fastsh se midió bajo Wine, solo en tamaño y datos: su costo y su velocidad en Windows, no.

## Repítelas

```bash
bench/ab-long.sh 5                  # costo real, salidas largas (unos $0.50 de tu plan)
bench/ab-fail.sh 5                  # costo real, comandos que fallan (unos $0.30)
bench/compare.sh                    # contra rtk, sin modelo
bench/agents.sh CARPETA "npm test"  # los seis agentes, sin cuenta
tersa measure bench/manifest.json   # las 12 salidas grabadas
python bench/fastsh.py …            # fastsh con esas salidas, en Windows o Wine
```
