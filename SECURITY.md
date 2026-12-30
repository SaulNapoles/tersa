# Security

[Leer en español](SECURITY.es.md)

tersa reads what your coding agent's commands print, in some agents runs those commands, and edits the agents' settings files during `tersa install`.

If you find a security problem, please don't open a public issue. Use GitHub's private vulnerability reporting on this repository (Security → Report a vulnerability). You'll get an answer as soon as possible.

Things worth knowing:

- Saved outputs are written to your OS cache folder with permissions for your user only, and deleted after 48 hours, the next time tersa saves one. `tersa uninstall` deletes them once no agent uses tersa. They can contain whatever your commands printed, including secrets.
- Allowing `mcp__tersa__run` permanently in Claude Code, or `tersa` in any agent, is equivalent to allowing any shell command.
- `tersa-wrap` only runs the known test, build, install and listing programs on tersa's list. It is not a security barrier: those can run any code of your project.
- tersa itself never uses the network. Only the installer does, to download the binary.
- The installers verify the SHA-256 of the downloaded binary against the release's `SHA256SUMS`, and install nothing without a match. Both files come from the same release: this protects from a broken download, not from someone who can change the release.
- From 0.7.0 on, every release file also has a [GitHub attestation](https://docs.github.com/en/actions/concepts/security/artifact-attestations): proof that this repository's release workflow built it, and from which commit. The installers don't check it. To do it yourself, with the GitHub CLI: `gh attestation verify FILE --repo SaulNapoles/tersa`.
