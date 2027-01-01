# Mediciones

[Read in English](BENCHMARKS.md)

Las secciones 1 y 2 se pueden repetir con:

```bash
go build -o tersa . && ./tersa measure bench/manifest.json
```

## 1. Tamaño de las salidas y qué se conserva

**Corpus:** 12 salidas reales de comandos corridos sobre el repositorio público de Express y dos scripts de prueba (npm, mocha, pytest, go, git, find, ls). Están en [`bench/corpus/`](bench/corpus).

- **Sin tersa:** lo que Claude Code le da al modelo, según sus [límites documentados](https://code.claude.com/docs/en/tools-reference): un comando exitoso se muestra completo hasta 30,000 caracteres y, si pasa de ahí, solo una vista previa de 2,000 y la ruta de un archivo; un comando que falla se recorta a unos 10,000 caracteres tomados de los primeros 30,000, así que el final de una salida más larga nunca llega.
- **Hook:** lo que deja el hook de Bash. Solo aplica a comandos que terminan con exit 0; Claude Code no deja que un hook reemplace la salida de un comando que falló.
- **Hook y `--wrap`:** el hook, y las pruebas, builds e instalaciones largas envueltas antes de correr (`tersa install --wrap`), para que también se acorten las que fallan.
- **Herramienta `run`:** lo que devuelve la herramienta MCP opcional con su presupuesto por defecto de 6,000 caracteres.
- **Datos clave:** frases que un agente necesita de cada salida (la prueba que falla, el mensaje de error, archivo y línea, el resumen final, el primer y último elemento). Cada celda es caracteres · datos que siguen presentes.

| Salida | Sin tersa | Hook | Hook y `--wrap` | Herramienta `run` |
|---|---:|---:|---:|---:|
| npm install (log detallado) | 2156 · 0/1 | 4107 · 1/1 | 4107 · 1/1 | 6008 · 1/1 |
| Pruebas de Express con 1 prueba fallida | 10040 · 0/5 | 10040 · 0/5 | 513 · 5/5 | 506 · 5/5 |
| git log --stat (120 commits) | 2155 · 1/1 | 4024 · 1/1 | 4024 · 1/1 | 6050 · 1/1 |
| find de archivos .go | 18862 · 2/2 | 3955 · 2/2 | 3955 · 2/2 | 5816 · 2/2 |
| go test -v (pasa) | 9431 · 1/1 | 145 · 1/1 | 145 · 1/1 | 136 · 1/1 |
| go build con 2 errores | 72 · 2/2 | 72 · 2/2 | 72 · 2/2 | 80 · 2/2 |
| pytest -v con 1 fallo | 10040 · 0/3 | 10040 · 0/3 | 710 · 3/3 | 703 · 3/3 |
| log de 3,200 líneas que termina en error | 10040 · 0/3 | 10040 · 0/3 | 10040 · 0/3 | 2097 · 3/3 |
| npm ls --all | 19244 · 1/1 | 1520 · 1/1 | 1520 · 1/1 | 1458 · 1/1 |
| go list -json (JSON grande) | 9196 · 1/1 | 1234 · 1/1 | 1234 · 1/1 | 1172 · 1/1 |
| ls -la /usr/bin | 2155 · 0/1 | 4036 · 1/1 | 4036 · 1/1 | 5954 · 1/1 |
| git diff pequeño | 3366 · 0/0 | 3366 · 0/0 | 3366 · 0/0 | 3373 · 0/0 |
| **Total** | **96757 · 8/21** | **52579 · 10/21** | **33722 · 18/21** | **33353 · 21/21** |
| Más pequeño |  | 46% | 65% | 66% |

La diferencia mayor está en lo que se conserva. Cuando una corrida larga de pruebas falla, Claude Code no muestra ni la prueba que falló ni el resumen, porque están al final; `--wrap` y `run` los conservan, en menos de 1,000 caracteres. `--wrap` no toca `python3 app.py`, porque tersa no puede saber si un programa tuyo termina algún día. En salidas de más de 30,000 caracteres, tersa manda *más* texto que la vista previa de Claude Code (de 4,000 a 6,000 caracteres en vez de 2,000), a cambio del final y los errores.

Antes de la versión 0.3.0, esta página suponía que Claude Code siempre mostraba 30,000 caracteres. Eso ya no es cierto y hacía ver el ahorro más grande.

## 2. Costo de una sesión (un modelo, no una medición)

Un resultado se paga una vez al entrar al contexto y otra vez, a precio de caché, en cada turno siguiente. Este modelo corre los 12 comandos y luego sigue trabajando 10 o 40 turnos más.

Supuestos:

- 30,000 tokens de contexto base (instrucciones, herramientas, CLAUDE.md).
- Tokens ≈ caracteres / 4.
- Proporciones de precio de Anthropic: leer de caché 0.1×, escribir a caché 1.25×, salida 5× el precio de entrada.
- 150 tokens de salida por llamada; 300 tokens nuevos en cada turno posterior.
- Con las herramientas MCP, los comandos independientes van en 5 lotes en vez de 12 llamadas.

Las cifras son tokens de entrada equivalentes (multiplica por el precio de entrada de tu modelo).

| Escenario | Llamadas | Costo con 10 turnos más | Costo con 40 turnos más |
|---|---:|---:|---:|
| Sin tersa | 12 | 160978 (0% menos) | 395771 (0% menos) |
| Hook | 12 | 130798 (19% menos) | 332458 (16% menos) |
| Hook y `--wrap` | 12 | 116643 (28% menos) | 304160 (23% menos) |
| Hook y herramientas MCP (lotes) | 5 | 78284 (51% menos) | 254498 (36% menos) |

Es una sesión con mucho uso de terminal. En una sesión típica buena parte del costo es leer y editar archivos, donde tersa no hace nada, así que el ahorro real será menor. Por eso importa la prueba A/B de abajo.

## 3. Lado a lado con rtk

```bash
bench/compare.sh        # necesita rtk instalado; no usa Claude
```

Corre 19 comandos reales en copias de Express, Cobra y Zod: con un archivo cambiado, pruebas que fallan, un error de lint, un script que truena y una compilación con 181 errores. rtk (1.4.0, la más reciente el 1 de enero de 2027) pasa por su propio hook de Claude Code, así que él decide qué reescribir. Todas las columnas incluyen los límites propios de Claude Code. Cada celda es caracteres · datos clave presentes. Los comandos y los datos los eligió el autor de tersa y están en [`bench/compare.json`](bench/compare.json); los datos deben existir en la salida original o el script se detiene. Medido el 1 de enero de 2027 con tersa 0.7.1. Algunas salidas son más largas que en versiones anteriores de esta tabla porque npm instala paquetes más nuevos: `npm ls --all` pasó de 19,309 a 25,811 caracteres.

| Comando | Sin nada | rtk | tersa | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|
| `git status` | 439 · 2/2 | 113 · 2/2 | 439 · 2/2 | 439 · 2/2 | 447 · 2/2 |
| `git diff` | 690 · 2/2 | 508 · 2/2 | 690 · 2/2 | 690 · 2/2 | 696 · 2/2 |
| `git log -30` | 26803 · 1/1 | 6949 · 1/1 | 3039 · 1/1 | 3039 · 1/1 | 3033 · 1/1 |
| `git log --stat -60` | 2155 · 1/1 | 2155 · 1/1 | 4090 · 1/1 | 4090 · 1/1 | 5983 · 1/1 |
| `cat lib/response.js` | 25105 · 3/3 | 25105 · 3/3 | 25105 · 3/3 | 25105 · 3/3 | 25113 · 3/3 |
| `sed -n '300,700p' lib/response.js` | 10155 · 2/2 | 10155 · 2/2 | 10155 · 2/2 | 10155 · 2/2 | 10163 · 2/2 |
| `grep -rn 'res.send(' test` | 12216 · 3/3 | 10547 · 3/3 | 9624 · 3/3 | 9624 · 3/3 | 12224 · 3/3 |
| `grep -rn 'deprecate' lib` | 245 · 1/1 | 245 · 1/1 | 245 · 1/1 | 245 · 1/1 | 253 · 1/1 |
| `find . -name '*.js' -path './test/*'` | 2132 · 3/3 | 790 · 1/3 | 1363 · 3/3 | 1363 · 3/3 | 2148 · 3/3 |
| `find node_modules -name package.json` | 18812 · 2/2 | 1706 · 0/2 | 7826 · 2/2 | 7826 · 2/2 | 4808 · 2/2 |
| `ls -la node_modules` | 21092 · 2/2 | 929 · 1/2 | 3898 · 2/2 | 3898 · 2/2 | 3892 · 2/2 |
| `npm ls --all` | 25811 · 2/2 | 25811 · 2/2 | 1816 · 2/2 | 1816 · 2/2 | 1762 · 2/2 |
| `npm test` | 10040 · 1/3 | 10040 · 1/3 | 10040 · 1/3 | 514 · 3/3 | 516 · 3/3 |
| `npx mocha --require test/support/env --reporter spec test/ test/acceptance/` | 10040 · 1/3 | 10040 · 0/3 | 10040 · 1/3 | 514 · 3/3 | 516 · 3/3 |
| `npx eslint .` | 372 · 2/2 | 231 · 2/2 | 372 · 2/2 | 372 · 2/2 | 388 · 2/2 |
| `node bench-crash.js` | 10040 · 0/3 | 10040 · 0/3 | 10040 · 0/3 | 10040 · 0/3 | 1110 · 3/3 |
| `go test -v ./...` | 10040 · 0/3 | 211 · 3/3 | 10040 · 0/3 | 284 · 3/3 | 285 · 3/3 |
| `go test ./...` | 7132 · 3/3 | 211 · 3/3 | 7132 · 3/3 | 337 · 3/3 | 337 · 3/3 |
| `npx tsc --noEmit -p tsconfig.json` | 10040 · 6/6 | 10040 · 6/6 | 10040 · 6/6 | 4581 · 6/6 | 4584 · 6/6 |
| **Total** | **203359 · 37/47** | **125826 · 34/47** | **125994 · 37/47** | **84932 · 44/47** | **78258 · 47/47** |

- **Dónde rtk es más corto:** `git status`, `git diff`, `eslint`, `find`, `ls` y, por muy poco, las pruebas de Go. También reescribe salidas pequeñas. tersa no toca nada de menos de 6,000 caracteres, salvo para agrupar rutas y en los informes de pruebas que fallan y errores de compilación.
- **Dónde tersa es mejor:** comandos que rtk deja casi como están, como `npm ls`, `npm test` y `tsc`.
- **Aquí el hook solo no alcanza.** Seis de los comandos largos fallan, y Claude Code no le permite cambiar esos, así que su total es prácticamente igual al de rtk. Con `--wrap` es 33% menor que el de rtk.
- **Qué se perdió:** rtk quita nombres de archivo en `find` y `ls`, y no ayuda cuando falla mocha. `--wrap` solo pierde el error de `node bench-crash.js`, porque nunca envuelve tus propios programas; `run` no pierde nada.
- Los dos guardan la salida completa de lo que recortan (`rtk recall`, `tersa show`).

**Una salida más corta no es lo mismo que un costo menor.** [JetBrains midió rtk 0.43](https://blog.jetbrains.com/ai/2026/07/rtk-claude-code-token-savings/) en 80 tareas reales: salió 7.6% más caro con esfuerzo bajo e igual con esfuerzo alto, porque las sesiones daban más turnos. Por eso el hook de tersa no recorta el texto que Claude pidió leer (`cat`, `sed -n`, `git diff`). El costo real de los dos está en las secciones 4 a 6.

## 4. Prueba A/B real en Claude Code

[`bench/ab.sh`](bench/ab.sh) le da a Claude Code las mismas tareas N veces sin tersa y N veces con tersa, en Express. Compara el `total_cost_usd` y el número de turnos que reporta el propio Claude Code. Cada corrida usa tu plan o crédito de Claude. Hay dos escenarios, que se reportan por separado:

- **`long`: comandos que funcionan e imprimen mucho.** `npm test` con toda la suite pasando, `npm ls --all` y `git log --stat -30`, sin tuberías. Claude reporta cuántas pruebas pasan, cuántos paquetes hay y qué 3 commits tocaron más archivos.
- **`broken`: una prueba que falla.** Claude la arregla y reporta cuántas dependencias hay y los últimos commits.

**El hook no recorta los comandos que terminan con error.** Claude Code los manda a otro evento (`PostToolUseFailure`), que no puede reemplazar la salida. Por eso en `broken` el hook no puede tocar un `npm test` que falla; solo puede actuar en los comandos que terminan con código 0. Para acortar los que fallan está `tersa install --wrap`, que este script no usa: su costo se mide en la sección 6.

Al final, el script muestra cuántas salidas recortó tersa, con `tersa stats --project express`. Si un escenario tiene 0, su diferencia de costo no dice nada de tersa.

```bash
bench/ab.sh 3            # 3 corridas por lado y escenario, modelo sonnet
ONLY=long bench/ab.sh 3  # un solo escenario (long o broken)
MODEL=opus bench/ab.sh 5
RTK=1 bench/ab.sh 3      # agrega un tercer lado con el hook de rtk
MCP=1 bench/ab.sh 3      # tersa con sus herramientas MCP, no solo el hook
```

### Resultado de `long`: 83% menos en 15 corridas, tras arreglos que salieron de esta misma tarea

29 de diciembre de 2026, Claude Code 2.1.358, modelo sonnet, la versión final de tersa 0.7.0 con solo el hook, 15 corridas por lado, una a la vez. Costo en USD · turnos.

| Ronda | Sin nada | Con el hook de tersa |
|---|---:|---:|
| 1 | 0.165 · 9 | 0.058 · 4 |
| 2 | 0.128 · 9 | 0.026 · 4 |
| 3 | 0.190 · 7 | 0.025 · 4 |
| 4 | 0.129 · 10 | 0.024 · 4 |
| 5 | 0.191 · 7 | 0.025 · 4 |
| 6 | 0.137 · 10 | 0.024 · 4 |
| 7 | 0.191 · 7 | 0.025 · 4 |
| 8 | 0.187 · 7 | 0.025 · 4 |
| 9 | 0.109 · 7 | 0.026 · 4 |
| 10 | 0.145 · 9 | 0.025 · 4 |
| 11 | 0.137 · 10 | 0.025 · 4 |
| 12 | 0.201 · 8 | 0.026 · 4 |
| 13 | 0.136 · 8 | 0.026 · 4 |
| 14 | 0.108 · 8 | 0.024 · 4 |
| 15 | 0.204 · 8 | 0.025 · 4 |
| **Promedio** | **0.157 · 8.3** | **0.027 · 4.0** |
| **Mediana** | **0.145** | **0.025** |
| **Respuestas correctas** | **15/15** | **15/15** |

**No tomes el 83% como lo que ahorra tersa.** Es una sola tarea en un solo proyecto, y tersa se cambió tres veces por lo que mostró esta tarea. En la sección 5 hay otras. Lo que cambió es que Claude ya no consulta dos veces: en las 15 corridas con tersa ejecutó los tres comandos y respondió.

**Qué dicen 15 corridas, y qué no.**

- La diferencia no es suerte: la corrida más cara con tersa ($0.058) costó cerca de la mitad que la más barata sin él ($0.108). Al remuestrear estas corridas, el ahorro queda entre 79% y 85% en 95 de cada 100 casos. Ese rango solo vale para esta tarea.
- Comparamos cada una de las 30 respuestas con la salida de los comandos. Pero 15 aciertos seguidos no prueban que nunca falle: un error en hasta una de cada cinco sesiones, más o menos, todavía podría no aparecer en 15 corridas.
- Una compilación anterior de 0.7.0, con el mismo conteo de paquetes, acertó 5 de 5 y costó 80% menos el mismo día (0.156 · 8.8 sin nada, 0.031 · 4.0 con tersa). Después corregimos cómo tersa acorta las pruebas, `git log` y las salidas de varios programas, y volvimos a medir.

**Antes del último arreglo, 4 de 15 respuestas fueron equivocadas con tersa, y ninguna sin él.** Son tres mediciones anteriores de 0.7.0, del mismo día, cada una con cinco corridas por lado:

| Medición | Sin nada | Con el hook de tersa | Diferencia | Correctas con tersa |
|---|---:|---:|---:|---:|
| Primera | 0.143 · 9.4 | 0.058 · 6.6 | 59% menos | 4/5 |
| Segunda | 0.137 · 9.0 | 0.061 · 6.0 | 55% menos | 4/5 |
| Tercera | 0.138 · 9.2 | 0.044 · 6.0 | 68% menos | 3/5 |

- **El error siempre fue el número de paquetes.** Claude tenía la lista completa (`tersa show ID --all | awk …`), pero su `awk` se saltaba las líneas dibujadas con `├─┬`. Sin tersa contó con `npm ls --all --parseable` o con el lock de npm, que son más fáciles de contar.
- **El arreglo:** ahora tersa cuenta los paquetes de `npm ls` y escribe los totales bajo el árbol. Los comparamos con la cuenta del propio npm en Express y en cuatro proyectos que no son parte de esta prueba: axios, npm, Commander y yargs. Si alguna línea del árbol deja dudas, como en Mocha, no da totales.
- **El otro arreglo:** el commit más nuevo de `git log` se cortaba sin decirlo y perdía su número de archivos. Claude tenía que pedirlo.
- **Claude también leyó menos.** Sin tersa abrió los mensajes de los tres commits y sus resúmenes tienen más detalle. Con tersa los resumió sobre todo a partir de sus títulos, y lo dijo. Parte del ahorro viene de ahí.
- "Cuántos paquetes" tiene más de una respuesta correcta: 424 instalados, 393 distintos (nombre y versión) o 681 entradas en el árbol. Aceptamos cualquiera. El número de pruebas y los tres commits fueron correctos en todas las corridas.

**Con 0.6.0, el mismo día,** los promedios fueron 0.144 · 9.2 sin nada y 0.119 · 8.8 con tersa: 17% menos, o 7% sin la ronda en que se equivocó, y dos de las cinco rondas costaron más. Aquella respuesta equivocada fue culpa de tersa: `tersa show ID | awk …` se detenía a los 12,000 caracteres sin un aviso visible, y Claude contó 201 paquetes. En otras rondas notó el corte y volvió a pedir la salida por partes, lo que costó turnos. Por eso 0.7.0 tiene `--all` y avisa por stderr. En la primera medición de 0.7.0, Claude usó `--all` para contar en las cinco rondas.

### Resultado de `broken`: sin ahorro en esta tarea

23 de diciembre de 2026, Claude Code 2.1.352, modelo sonnet, tersa 0.3.0 (hook y herramientas MCP), rtk 1.1.0. Costo en USD · turnos. Las nueve corridas arreglaron la prueba.

| Ronda | Sin nada | Con tersa | Con el hook de rtk |
|---|---:|---:|---:|
| 1 (caché fría) | 0.144 · 5 | 0.146 · 4 | 0.139 · 4 |
| 2 | 0.042 · 3 | 0.051 · 4 | 0.048 · 4 |
| 3 | 0.042 · 3 | 0.081 · 7 (alterada) | 0.048 · 4 |

- **No había nada que compactar.** Claude limitó la salida por su cuenta (`npm test 2>&1 \| tail -40`) y juntó comandos con `;` en una sola llamada a Bash. Ningún resultado pasó de 2,300 caracteres, así que ni el hook de tersa ni `run` tenían qué recortar, y `run_batch` no ahorró turnos.
- **Las herramientas MCP tienen un precio fijo:** 1,034 tokens más en cada petición. El hook solo no agrega nada.
- En la ronda 3 con tersa falló una vez otra prueba, sin relación, y Claude la investigó. Los lados corrían al mismo tiempo y probablemente se estorbaron; el script ahora los corre uno por uno. Una ronda anterior, un lado a la vez, costó 0.047 sin nada, 0.098 con tersa y 0.058 con rtk.
- Tres rondas de una sola tarea no miden diferencias pequeñas. Sí muestran que el ahorro de las secciones 1 a 3 solo aparece cuando una salida larga de verdad llega a Claude.

### La misma tarea con solo el hook

El mismo día, tersa 0.4.0 como se instala por defecto, una corrida a la vez. Costo en USD · turnos. Las seis corridas arreglaron la prueba.

| Ronda | Sin nada | Con el hook de tersa |
|---|---:|---:|
| 1 | 0.057 · 4 | 0.054 · 4 |
| 2 | 0.041 · 3 | 0.040 · 3 |
| 3 | 0.040 · 3 | 0.058 · 4 (caché fría) |
| **Promedio** | **0.046** | **0.051** |

El hook nunca intervino: el resultado más grande tuvo 1,883 caracteres. En las rondas 1 y 2 la primera petición midió lo mismo en los dos lados, así que el precio fijo de las herramientas MCP desapareció. La ronda 3 dio un turno más y encontró menos de su prompt en la caché, algo normal entre corridas. En una tarea así, no esperes ahorro.

El mismo prompt puede tomar caminos distintos, así que 3 a 5 corridas por lado dan una dirección, no una cifra exacta. Los resultados de tu máquina son bienvenidos en un issue o pull request.

## 5. Costo real cuando llegan salidas largas a Claude

[`bench/ab-long.sh`](bench/ab-long.sh) le pide a Claude Code correr cinco comandos tal como están escritos y responder cinco preguntas. Cada herramienta se instala como lo hace su propio instalador, en su propia copia del proyecto: el hook de tersa, y el hook de rtk con su `RTK.md`. 1 de enero de 2027, Claude Code 2.1.358, modelo haiku, tersa 0.7.1, rtk 1.4.0, cinco corridas por lado. Costo promedio en USD · turnos. Las 60 respuestas fueron correctas.

| Tarea | Sin nada | rtk | tersa | tersa contra nada | tersa contra rtk |
|---|---:|---:|---:|---:|---:|
| Express: `git log`, `npm ls`, `grep`, `ls`, `find` | 0.0112 · 6.0 | 0.0071 · 7.4 | **0.0041 · 6.0** | 63% menos | 42% menos |
| Go: `go test -v`, `go doc`, `ls`, `grep`, `go list` | 0.0092 · 7.0 | 0.0061 · 7.0 | **0.0050 · 7.4** | 46% menos | 18% menos |
| Flask: `git log --stat`, `grep`, `git diff --stat`, `pydoc`, `find` | 0.0090 · 6.0 | 0.0084 · 8.0 | **0.0054 · 6.0** | 40% menos | 36% menos |
| Commander: `find`, `git log --stat`, `jest`, `grep`, `ls` | 0.0105 · 6.0 | 0.0070 · 7.8 | **0.0043 · 6.0** | 59% menos | 39% menos |

- **Lo que cuesta es volver a mirar.** Con rtk, Claude corrió de uno a tres comandos más en cada corrida para encontrar algo que rtk había quitado: el nombre de un archivo, un tamaño exacto, si existe una carpeta. Con tersa solo pasó en Go. Ahí Claude tuvo que buscar en qué archivo está una prueba, igual que sin nada, y en tres de cinco corridas volvió a leer qué devuelve `strings.Cut`: el esquema que tersa deja de `go doc` no lo dice. En las otras dos lo respondió de memoria, y lo dijo.
- **Qué tarea es justa.** Los comandos y preguntas de Commander se escribieron antes de ver qué hacía cada herramienta con ellos, y se midió antes de cambiar nada por esa tarea: 0.0101 sin nada, 0.0068 con rtk y 0.0050 con tersa (50% y 26% menos). Después arreglamos lo que Claude había tenido que buscar otra vez, y la tabla muestra la versión actual. Los otros tres proyectos ya se habían usado para mejorar tersa.
- **Compara dentro de una fila.** La misma tarea cuesta hasta 20% más o menos de una tanda a otra, por lo que ya está en la caché del prompt.
- **Estas tareas fuerzan salidas largas.** Muestran lo que vale el hook cuando ocurren, no qué tan seguido ocurren: mira la sección 4.
- **Versiones anteriores.** Con tersa 0.6.0, el 23 de diciembre de 2026, el ahorro contra nada fue de 63% en Express, 48% en Go, 40% en Flask y 55% en Commander. Con 0.5.0, el mismo día: 51%, 39% y 34% en las tres primeras. La tarea de Go corre sobre el código de la propia tersa, que ha crecido desde entonces.

## 6. Costo real cuando falla un comando largo

[`bench/ab-fail.sh`](bench/ab-fail.sh) le pide a Claude Code correr un comando que falla. En Express y Cobra, una suite con una prueba rota: cuál, en qué archivo y línea, y qué esperaba. En Zod, una compilación con 181 errores después de renombrar un campo en un solo lugar: qué archivos rompió y qué errores tienen otra causa. Misma fecha, versiones y modelo que la sección 5, 5 corridas por lado. Costo promedio en USD · turnos · respuestas correctas.

| Tarea | Sin nada | rtk | tersa | tersa `--wrap` |
|---|---:|---:|---:|---:|
| Express: `npm test` | 0.0028 · 4.4 · 5/5 | 0.0024 · 3.2 · 2/5 | 0.0024 · 3.2 · 1/5 | **0.0010 · 2.0 · 5/5** |
| Cobra: `go test -v` | 0.0026 · 3.8 · 5/5 | **0.0010 · 2.0 · 5/5** | 0.0026 · 4.2 · 5/5 | **0.0010 · 2.0 · 5/5** |
| Zod: `tsc` | 0.0041 · 4.8 · 5/5 | 0.0047 · 5.6 · 5/5 | 0.0045 · 4.6 · 5/5 | **0.0034 · 3.6 · 5/5** |

- **Con `--wrap`, el comando corrió una sola vez en las 15 corridas.** Sin nada, Claude lo corrió 32 veces, entero o en parte, y con rtk 25, porque la primera vez no vio lo que buscaba.
- **Sin ayuda, a veces no encuentra el fallo.** Claude Code corta un comando que falla a 10,000 caracteres, y lo que pasa de los primeros 30,000 nunca llega. En Express ahí estaba el error. rtk deja `npm test` como está y el hook no puede actuar, así que en las tres primeras columnas Claude leyó exactamente el mismo texto: 8 de esas 15 respuestas fueron correctas, y cómo se reparten es azar. En las otras 7 se rindió, nombró otra prueba o confundió el valor esperado con el real. Rendirse sale más barato, lo que baja esos promedios.
- **Un hook que actúa después no lo arregla:** Claude Code no le permite cambiar la salida de un comando que falló, y por eso existe `--wrap`. El hook solo actuó en una de estas 15 corridas, en Zod, porque Claude terminó su línea con `; echo "EXIT:$?"`. Cualquier otra diferencia entre "Sin nada" y "tersa" es azar.
- **Con Go, rtk y tersa quedan iguales:** los dos dejan el fallo en menos de 300 caracteres.
- **En Zod todas las respuestas dieron los archivos correctos y los dos errores con otra causa.** Algunas contaron mal los errores, algo que la pregunta no pedía. Parte del costo es el código que Claude leyó después para explicarlos.

## 7. Otros agentes

[`bench/agents.sh`](bench/agents.sh) instala cada herramienta en los programas reales de Claude Code 2.1.357, Codex 0.180.0, Gemini CLI 0.74.1, OpenCode 1.19.6, Antigravity CLI 1.6.3 y Copilot CLI 1.0.129, en carpetas temporales, y corre un comando. Un modelo simulado en la misma computadora pide el comando y registra lo que recibe, así que no necesita cuenta ni cuesta nada. Mide tamaño y datos, no costo. 23 de diciembre de 2026, tersa 0.6.0, rtk 1.4.0. No hemos repetido esta prueba con 0.7.1; desde 0.7.0 la nota de cada salida acortada tiene de 32 a 37 caracteres más. Caracteres recibidos · datos clave.

**Comandos que fallan.** `go test` en Cobra y `npm test` en Express con una prueba rota; `tsc` en Zod con 181 errores, dos de ellos por otra causa. Son los proyectos que prepara `bench/ab-fail.sh`. Codex corrió `npm test` sin su sandbox, porque las pruebas de Express abren puertos de red.

| Agente | | `go test -v` | `go test` | `npm test` | `tsc` |
|---|---|---:|---:|---:|---:|
| Claude Code | sin nada | 10,040 · 0/3 | 7,141 · 3/3 | 10,040 · 1/3 | 10,040 · 4/4 |
|  | rtk | 222 · 3/3 | 222 · 3/3 | 10,040 · 1/3 | 10,040 · 4/4 |
|  | tersa | 10,040 · 0/3 | 7,141 · 3/3 | 10,040 · 1/3 | 10,040 · 4/4 |
|  | tersa `--wrap` | 264 · 3/3 | 317 · 3/3 | 493 · 3/3 | 4,538 · 4/4 |
| Codex | sin nada | 10,211 · 0/3 | 7,235 · 3/3 | 9,859 · 3/3 | 10,208 · 4/4 |
|  | rtk | 314 · 3/3 | 314 · 3/3 | 9,859 · 3/3 | 10,209 · 4/4 |
|  | tersa | 356 · 3/3 | 409 · 3/3 | 586 · 3/3 | 4,632 · 4/4 |
| Gemini CLI | sin nada | 41,286 · 0/3 | 7,559 · 3/3 | 41,748 · 3/3 | 21,990 · 4/4 |
|  | rtk | 397 · 3/3 | 397 · 3/3 | 41,746 · 3/3 | 22,157 · 4/4 |
|  | tersa | 440 · 3/3 | 493 · 3/3 | 682 · 3/3 | 4,750 · 4/4 |
| OpenCode | sin nada | 51,470 · 3/3 | 7,130 · 3/3 | 49,677 · 3/3 | 21,700 · 4/4 |
|  | rtk | 211 · 3/3 | 211 · 3/3 | 49,663 · 3/3 | 21,790 · 4/4 |
|  | tersa | 266 · 3/3 | 319 · 3/3 | 496 · 3/3 | 4,540 · 4/4 |
| Antigravity | sin nada | 10,657 · 0/3 | 8,111 · 3/3 | 10,625 · 3/3 | 10,900 · 4/4 |
|  | rtk | 387 · 3/3 | 387 · 3/3 | 10,568 · 3/3 | 10,990 · 4/4 |
|  | tersa | 428 · 3/3 | 481 · 3/3 | 1,314 · 3/3 | 5,383 · 4/4 |
| Copilot CLI | sin nada | 1,046 · 0/3 | 7,169 · 3/3 | 1,046 · 0/3 | 1,046 · 2/4 |
|  | rtk | 250 · 3/3 | 250 · 3/3 | 1,042 · 0/3 | 1,042 · 2/4 |
|  | tersa | 292 · 3/3 | 345 · 3/3 | 521 · 3/3 | 4,566 · 4/4 |

**Comandos que funcionan,** en Express:

| Agente | | `git log -30` | `ls -la node_modules` |
|---|---|---:|---:|
| Claude Code | sin nada | 26,298 · 1/1 | 20,864 · 2/2 |
|  | rtk | 6,654 · 1/1 | 917 · 1/2 |
|  | tersa | 2,942 · 1/1 | 3,807 · 2/2 |
|  | tersa `--wrap` | 2,942 · 1/1 | 3,807 · 2/2 |
| Codex | sin nada | 10,208 · 1/1 | 10,208 · 1/2 |
|  | rtk | 6,760 · 1/1 | 1,022 · 1/2 |
|  | tersa | 3,047 · 1/1 | 3,912 · 2/2 |
| Gemini CLI | sin nada | 26,991 · 1/1 | 21,264 · 2/2 |
|  | rtk | 6,925 · 1/1 | 1,136 · 1/2 |
|  | tersa | 3,148 · 1/1 | 3,996 · 2/2 |
| OpenCode | sin nada | 26,299 · 1/1 | 20,865 · 2/2 |
|  | rtk | 6,655 · 1/1 | 918 · 1/2 |
|  | tersa | 2,942 · 1/1 | 3,807 · 2/2 |
| Antigravity | sin nada | 10,653 · 1/1 | 10,545 · 1/2 |
|  | rtk | 7,105 · 1/1 | 1,232 · 1/2 |
|  | tersa | 3,100 · 1/1 | 3,890 · 2/2 |
| Copilot CLI | sin nada | 1,046 · 1/1 | 1,046 · 0/2 |
|  | rtk | 6,694 · 1/1 | 957 · 1/2 |
|  | tersa | 2,982 · 1/1 | 3,847 · 2/2 |

- **Los datos** son el nombre de la prueba rota, su archivo y línea, y la aserción; en Zod, el error con otra causa y tres archivos; en `ls`, dos paquetes.
- **Con Go, rtk es un poco más corta que tersa,** con los mismos datos. Deja `npm test` y `tsc` casi como están.
- **Claude Code necesita `--wrap`** para los comandos que fallan: no permite que un hook cambie su salida después.
- **OpenCode no le dice al modelo que un comando falló.** El resultado de tersa es el único que muestra el código de salida.
- **Lo que muestra cada agente por su cuenta** depende de dónde estén los datos. Codex conserva 10,000 caracteres del inicio y el final. Claude Code hace lo mismo con un comando que falla, pero solo de sus primeros 30,000. Copilot CLI da unos 1,000 del inicio y el nombre de un archivo con el resto.

**Comandos que tardan.** Antigravity manda a segundo plano lo que tarda más de 10 segundos, y Copilot CLI lo que tarda más de 30 si el modelo no pide esperar más. Entregan la salida después por otra vía. Un `make` que imprime el `go test -v` fallido después de 14 y 34 segundos:

| Agente | Tarda | Sin nada | rtk | tersa |
|---|---:|---:|---:|---:|
| Antigravity | 14 s | 11,252 · 0/3 | 3,159 · 0/3 | **1,445 · 3/3** |
| Copilot CLI | 34 s | 1,334 · 0/3 | 2,295 · 0/3 | **624 · 3/3** |

Aquí rtk solo ve `make`. Si el agente corre `go test` directamente, rtk también conserva el fallo.

**Reglas de permisos.** En el CLI real de Antigravity: con una regla que permite `make`, tersa no lo envuelve y acorta su resultado después; con reglas para `make` y `tersa-wrap`, lo envuelve; una regla que lo prohíbe lo sigue prohibiendo; sin reglas, Antigravity pregunta o no igual que sin tersa.

**Cursor** pide una cuenta hasta para arrancar, así que no pudimos correrlo. Leímos en el código de su CLI cómo usa la respuesta del hook y comprobamos que la de tersa tiene esa forma.

**Terminales.** `TestRandomLinesDoTheSame` escribe líneas de comandos al azar (comillas, variables, comodines, `&&`, subshells) y compara lo que imprime cada una y su código de salida, con y sin `tersa-wrap`, en zsh, bash, sh, dash, ksh y tcsh. En una terminal real, Ctrl-C detiene un comando envuelto y no deja nada corriendo. fish y nushell no se probaron, y en Windows solo lo que cubren nuestro CI y Wine.

## 8. fastsh con las salidas grabadas

[fastsh](https://github.com/QwinkleTee/fastsh) (2.0.3) solo corre en Windows. Para compararla, [`bench/fastsh.py`](bench/fastsh.py) hace que su herramienta `run` ejecute un programa pequeño que imprime cada salida grabada de la sección 1 y termina con el mismo código. La corrimos bajo Wine 11.23 el 1 de enero de 2027; las columnas de tersa son de 0.7.1. Caracteres · datos clave:

| Salida | fastsh, como se instala | fastsh, compact, 8,000 bytes | fastsh, compact, 4,000 bytes | tersa `--wrap` | tersa `run` |
|---|---:|---:|---:|---:|---:|
| npm install (log detallado) | 16002 · 1/1 | 7676 · 1/1 | 3664 · 1/1 | 4107 · 1/1 | 6008 · 1/1 |
| Pruebas de Express con 1 prueba fallida | 14679 · 2/5 | 7286 · 2/5 | 3605 · 2/5 | 513 · 5/5 | 506 · 5/5 |
| git log --stat (120 commits) | 32657 · 1/1 | 7894 · 1/1 | 3892 · 1/1 | 4024 · 1/1 | 6050 · 1/1 |
| find de archivos .go | 16346 · 2/2 | 7873 · 2/2 | 3887 · 2/2 | 3955 · 2/2 | 5816 · 2/2 |
| go test -v (pasa) | 9448 · 1/1 | 768 · 1/1 | 768 · 1/1 | 145 · 1/1 | 136 · 1/1 |
| go build con 2 errores | 98 · 2/2 | 98 · 2/2 | 98 · 2/2 | 72 · 2/2 | 80 · 2/2 |
| pytest -v con 1 fallo | 751 · 3/3 | 751 · 3/3 | 751 · 3/3 | 710 · 3/3 | 703 · 3/3 |
| log de 3,200 líneas que termina en error | 16177 · 2/3 | 7805 · 2/3 | 3778 · 2/3 | 10040 · 0/3 | 2097 · 3/3 |
| npm ls --all | 12933 · 1/1 | 6079 · 1/1 | 3925 · 1/1 | 1520 · 1/1 | 1458 · 1/1 |
| go list -json (JSON grande) | 9213 · 1/1 | 1137 · 1/1 | 1137 · 1/1 | 1234 · 1/1 | 1172 · 1/1 |
| ls -la /usr/bin | 16159 · 1/1 | 7814 · 1/1 | 3812 · 1/1 | 4036 · 1/1 | 5954 · 1/1 |
| git diff pequeño | 3383 · 0/0 | 3383 · 0/0 | 3383 · 0/0 | 3366 · 0/0 | 3373 · 0/0 |
| **Total** | **147846 · 17/21** | **58564 · 17/21** | **32700 · 17/21** | **33722 · 18/21** | **33353 · 21/21** |

- **Como se instala, corta en 16,384 caracteres** y conserva el inicio y el final. Con `compact` también junta líneas, y el límite se puede bajar.
- **Es tan buena como tersa con pytest y Go.** En Express conserva la aserción, pero pierde el nombre de la prueba y los totales, y en el log largo pierde una advertencia que está en el medio. Ahí queda mejor que `--wrap`, que nunca toca tus propios programas.
- **Sus herramientas van en cada petición:** 5,551 caracteres de definiciones, unos 725 tokens según su autor.
- **Su ventaja principal no se mide aquí: la velocidad en Windows.** Sus [propias mediciones](https://github.com/QwinkleTee/fastsh/blob/main/BENCHMARKS.md) reportan 31% menos tiempo en trabajos con muchos lotes a un precio 5% mayor, y un precio 18% mayor en seis tareas cotidianas.
