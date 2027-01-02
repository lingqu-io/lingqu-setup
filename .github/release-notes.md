One command to install, configure, and verify Claude Code, Codex, and Antigravity CLI (plus desktop apps) for [Lingqu (lingqu.io)](https://lingqu.io/?utm_source=github&utm_medium=release&utm_campaign=setup), a verifiable AI gateway on our own US channels.

- **Verifiable original models**: `Claude (Official)` is zero injection and live-signed; `Claude (Official)` and `OpenAI (Official)` pass through provider-signed reasoning blocks you can verify yourself.
- **Real USD, no multipliers**: Transparent per-million-token pricing, full prompt-cache discounts via sticky sessions, and no prompt collection.
- **Safe setup**: Existing configs are backed up first and can be restored anytime with `lingqu restore`.

[Website](https://lingqu.io/?utm_source=github&utm_medium=release&utm_campaign=setup) · [Models & Pricing](https://lingqu.io/models?utm_source=github&utm_medium=release&utm_campaign=setup) · [Plans](https://lingqu.io/plans?utm_source=github&utm_medium=release&utm_campaign=setup) · [Enterprise](https://lingqu.io/dedicated?utm_source=github&utm_medium=release&utm_campaign=setup) · [Sign up](https://lingqu.io/register?utm_source=github&utm_medium=release&utm_campaign=setup)

### Install or update

macOS / Linux:

```sh
curl -fsSL https://lingqu.io/setup.sh | sh
```

Windows (PowerShell):

```powershell
irm https://lingqu.io/setup.ps1 | iex
```

Already installed? Run `lingqu update`.

### Verify a download

Every binary is built reproducibly by this repository's release workflow and pinned by SHA-256 in the install scripts. To verify a downloaded binary:

```sh
gh attestation verify lingqu_darwin_arm64 --repo lingqu-io/lingqu-setup
```
