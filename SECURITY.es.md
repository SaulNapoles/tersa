# Seguridad

[Read in English](SECURITY.md)

tersa lee lo que imprimen los comandos de tu agente, en algunos agentes corre esos comandos, y edita los archivos de configuración de los agentes durante `tersa install`.

Si encuentras un problema de seguridad, por favor no abras un issue público. Usa el reporte privado de vulnerabilidades de GitHub en este repositorio (Security → Report a vulnerability). Recibirás respuesta lo antes posible.

Conviene saber:

- Las salidas guardadas se escriben en la carpeta de caché del sistema, con permisos solo para tu usuario, y se borran a las 48 horas. Pueden contener lo que tus comandos imprimieron, secretos incluidos.
- Permitir `mcp__tersa__run` para siempre en Claude Code, o `tersa` en cualquier agente, equivale a permitir cualquier comando de shell.
- `tersa-wrap` solo corre los programas de pruebas, compilación, instalación y listado de la lista de tersa. No es una barrera de seguridad: esos pueden correr cualquier código de tu proyecto.
- tersa nunca usa la red. Solo la usa el instalador, para bajar el binario.
- Los instaladores revisan el SHA-256 del binario descargado contra el `SHA256SUMS` de la versión.
