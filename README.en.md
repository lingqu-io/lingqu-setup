# Lingqu setup

[中文](README.md) · [Русский](README.ru.md)

One command connects Claude Code, Codex and Antigravity CLI to [Lingqu](https://lingqu.io/?utm_source=github&utm_medium=readme&utm_campaign=setup).

macOS / Linux:

```sh
curl -fsSL https://lingqu.io/setup.sh | sh
```

Windows (PowerShell):

```powershell
irm https://lingqu.io/setup.ps1 | iex
```

```
 Lingqu setup                                                     2/5  Groups
 ────────────────────────────────────────────────────────────────────────────
 Choose the groups to set up
 You can pick several. Each group uses its own key.

 ❯ ◉ Claude (Official)        Claude Code   recommended
   ○ OpenAI (Official)        Codex
   ○ Antigravity (Official)   Antigravity CLI
   ○ Claude (Kiro)            Claude Code
```

## How it works

1. Say what you will use it for, and the wizard suggests a group.
2. Paste a key for that group. The wizard can open the console so you can create one. If you have no account yet, [sign up](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup) first.
3. Choose the model and permissions.
4. Read through the changes, confirm, and let the client send one test message.

If a client is missing, the wizard installs it with the vendor's own command.

Run `lingqu` again at any time to change the group, model or key, check the setup, or restore your previous settings. The interface comes in Chinese, English and Russian; press `L` to switch.

| Command | What it does |
|---|---|
| `lingqu` | Open the wizard |
| `lingqu restore` | Go back to the settings you had before Lingqu |
| `lingqu --plain` | Ask plain questions without the full-screen interface, for screen readers |
| `lingqu version` | Print the version |
| `lingqu license` | Print the license and the third-party notices |

## Files it changes

| Group | Client | Files |
|---|---|---|
| Claude (Official), Claude (Kiro) | Claude Code | `~/.claude/settings.json` |
| OpenAI (Official) | Codex | `~/.codex/config.toml`, with the key in a separate file |
| Antigravity (Official) | Antigravity CLI | `~/.gemini/config/config.json`, `~/.gemini/antigravity-cli/settings.json` |

- Only the settings needed for the connection change. Your other settings, comments and their order stay as they are.
- If a shell startup file or the Windows user environment sets a variable that would affect the new setup, the wizard lists it and turns it off only if you agree.
- Original files, the change record and the Codex key are kept in `~/.config/lingqu/`, or `%APPDATA%\lingqu` on Windows.
- Restoring keeps any setting you changed yourself afterwards. If it is one the wizard had written, or the file is gone, the backup of the original stays too, and the wizard tells you where it is.

## Claude Code permissions

The wizard turns off Claude Code's auto mode and then lets you choose:

- **Don't ask** (recommended): Claude Code runs commands and changes or deletes files without asking you. Use it only in projects you trust, and commit to git first.
- **Ask every time**: it asks before running commands and changing files.

Claude Code always asks when it runs as root. Antigravity CLI is set to ask you for approval. Codex sends its approval requests to you instead of an automatic reviewer; an `approval_policy` or sandbox you set earlier stays as it is.

## Keys and network

- Your key stays on your computer and is sent only to `api.lingqu.io`.
- If your terminal sets `ANTHROPIC_API_KEY`, Claude Code sends it along. The wizard writes an empty value for it in Claude Code's settings.
- The install script downloads the program from this repository's GitHub release page. It contains the SHA-256 of every file and installs nothing that does not match.
- GitHub Actions builds the programs on the release page in this repository. You can check the installed one yourself:

  ```sh
  gh attestation verify ~/.local/bin/lingqu --repo lingqu-io/lingqu-setup
  ```

## Uninstall

```sh
lingqu restore
rm ~/.local/bin/lingqu
```

On Windows, delete `%USERPROFILE%\.local\bin\lingqu.exe`.

The `~/.local/bin` entry that the install script added to PATH stays, because the clients' own installers use that folder too. If you don't need it, remove it from your shell startup file or from the user Path on Windows.

## Build from source

You need the Go version named in `go.mod`.

```sh
go build -o lingqu .
go test ./...
```

### Check the installed program

The same source and the same Go version always give identical files, so you can confirm that the program you installed was built from the public source. Run this on macOS, Linux or WSL, with the version that `lingqu version` shows in place of `1.0.0`:

```sh
v=1.0.0
git clone --branch "v$v" https://github.com/lingqu-io/lingqu-setup
cd lingqu-setup
scripts/build.sh "$v" dist
cat dist/checksums.txt
```

Then run `shasum -a 256 ~/.local/bin/lingqu` (`sha256sum` on Linux, `Get-FileHash` on Windows). The result should match the line for your system in `dist/checksums.txt`. The install scripts contain the same values. A Go version other than the one in `go.mod` gives different files.

## Reporting a security problem

Please report it privately through [Report a vulnerability](https://github.com/lingqu-io/lingqu-setup/security/advisories/new) in this repository, not in a public issue. Leave full keys out of the report and screenshots.

## Notes

This project connects to Lingqu only. Lingqu is not affiliated with Anthropic, OpenAI or Google. Claude Code, Codex and Antigravity are products of their respective companies.

If something doesn't work, see the [guide](https://lingqu.io/guide).

## License

The source is public so that you can read, build and check it, but this is not open-source software. You may use it to connect your own clients to Lingqu, and modify it yourself for that purpose. Without written permission you may not use it to connect to other services, use it in a product that competes with Lingqu, or republish it, modified or not. See the [license](LICENSE) for the full terms and [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) for the third-party components.
