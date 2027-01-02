<a href="https://lingqu.io/?utm_source=github&amp;utm_medium=readme&amp;utm_campaign=setup">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.svg">
    <img src=".github/banner/en-light.svg" width="100%" alt="Lingqu, a verifiable AI gateway. Our own US channels. Claude, GPT and Gemini carry their makers' original signatures, which you can verify yourself. Works with Claude Code, Codex and Antigravity CLI.">
  </picture>
</a>

# Lingqu setup

[中文](README.md) · [Русский](README.ru.md)

[Website](https://lingqu.io/?utm_source=github&utm_medium=readme&utm_campaign=setup) · [Models & Pricing](https://lingqu.io/models?utm_source=github&utm_medium=readme&utm_campaign=setup) · [Plans](https://lingqu.io/plans?utm_source=github&utm_medium=readme&utm_campaign=setup) · [Enterprise](https://lingqu.io/dedicated?utm_source=github&utm_medium=readme&utm_campaign=setup) · [Guide](https://lingqu.io/guide?utm_source=github&utm_medium=readme&utm_campaign=setup) · [Sign up](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup)

[Lingqu (lingqu.io)](https://lingqu.io/?utm_source=github&utm_medium=readme&utm_campaign=setup) is a **verifiable AI gateway** for individual developers and teams: our own US channels serving official-channel Claude, GPT, and Gemini, priced transparently in real US dollars with no multipliers and no prompt collection.

Run one command below to install, configure, and verify Claude Code, Codex, and Antigravity CLI (plus desktop apps). Originals are backed up first and reversible anytime.

macOS / Linux:

```sh
curl -fsSL https://lingqu.io/setup.sh | sh
```

Windows (PowerShell):

```powershell
irm https://lingqu.io/setup.ps1 | iex
```

## Why Lingqu (lingqu.io)

- **Our own US channels, no middlemen**: We open upstream accounts and API keys directly with each provider in the US and maintain them ourselves. Every group is isolated by channel with no mixing, and out-of-stock channels are shown honestly.
- **Original models you can verify with one command**: `Claude (Official)` is zero injection and live-signed (no system instructions added to Claude Code requests, signed live by Anthropic). `Claude (Official)` and `OpenAI (Official)` pass through provider-signed encrypted reasoning blocks where changing a single character causes rejection; run the public check script in the [guide](https://lingqu.io/guide?utm_source=github&utm_medium=readme&utm_campaign=setup) with your own key.
- **Real US dollars, no multipliers**: Your balance is in real USD and the rate on [Models & Pricing](https://lingqu.io/models?utm_source=github&utm_medium=readme&utm_campaign=setup) is the exact rate you pay, with no model or group multipliers. Inspect itemized requests in the console or export CSV to reconcile.
- **Prompt cache stays warm in long sessions**: Lingqu preserves official prompt-cache discounts and binds each session to one upstream credential, so repeated context in long Claude Code and Codex sessions is billed at the cache rate.
- **No prompt collection; built for individuals and teams**: We do not collect or sell your prompts. Individuals can [sign up](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup) for pay-as-you-go or [plans](https://lingqu.io/plans?utm_source=github&utm_medium=readme&utm_campaign=setup) using Alipay, USDT (TRC-20 / TON), or Monero (XMR). Teams can request dedicated capacity, monthly billing, and invoicing through the [Enterprise plan](https://lingqu.io/dedicated?utm_source=github&utm_medium=readme&utm_campaign=setup) (contact us before paying for invoices).

## What the wizard does

- **No hand-editing, tested end to end**: Pick models and permissions interactively, clear conflicting environment variables with your approval, review every diff before writing, and verify with a live test from the official client.
- **Installs missing clients for you**: Runs each vendor's official installer; from mainland China, downloads Claude Code and Codex from a local npm mirror while verifying npm signatures and SHA-512.
- **Non-destructive and reversible**: Touches only the fields needed for Lingqu while keeping your other settings, comments, and order intact. Backs up originals first; revert anytime with `lingqu restore` or `lingqu uninstall`.
- **Public source, byte-for-byte verifiable**: Install scripts pin SHA-256 checksums, releases ship with GitHub Actions attestations (`gh attestation verify`) and reproducible builds, and keys stay on your machine and go only to `api.lingqu.io`.

```
 Lingqu setup                                                     1/4  Choice
 ────────────────────────────────────────────────────────────────────────────
 Which do you want to use?
 Pick one or more (one key each). Backed up first, reversible anytime.

 ❯ ○ Claude   recommended
   ○ Codex    recommended
   ○ Antigravity (Gemini)
   ○ Claude (Kiro)
```

## How it works

1. Pick what you want to use: Claude, Codex or Antigravity (Gemini). You can pick several.
2. Paste a key for the matching group. The wizard can open the console so you can create one. If you have no account yet, [sign up](https://lingqu.io/register?utm_source=github&utm_medium=readme&utm_campaign=setup) first.
3. Choose the model and permissions.
4. Read through the changes, confirm, and let the client send one test message.

If a client is missing, the wizard installs it with the vendor's own command. In mainland China, it downloads Claude Code and Codex from an npm mirror there instead.

Desktop apps work too. Codex (in the ChatGPT desktop app) and the Antigravity desktop app share their settings with the command-line clients: reopen the app and it works, with no account sign-in. The Claude desktop app needs one import by hand: the wizard writes the file and lists the steps. If only the desktop app is installed, the wizard asks whether you want the command-line client as well. It recognizes the desktop apps on macOS and Windows but does not install them.

Run `lingqu` again at any time to change the group, model or key, check the setup, or restore your previous settings. The interface comes in Chinese, English and Russian; press `L` to switch.

| Command | What it does |
|---|---|
| `lingqu` | Open the wizard |
| `lingqu restore` | Go back to the settings you had before Lingqu |
| `lingqu update` | Update the wizard |
| `lingqu uninstall` | Restore those settings, then delete the wizard |
| `lingqu --plain` | Ask plain questions without the full-screen interface, for screen readers |
| `lingqu version` | Print the version |
| `lingqu license` | Print the license and the third-party notices |

## Files it changes

| Group | Client | Files |
|---|---|---|
| Claude (Official), Claude (Kiro) | Claude Code | `~/.claude/settings.json` |
| Claude (Official), Claude (Kiro) | Claude desktop app | `~/.config/lingqu/claude-desktop.json`, which you import in the app |
| OpenAI (Official) | Codex | `~/.codex/config.toml`, with the key in a separate file |
| Antigravity (Official) | Antigravity CLI | `~/.gemini/config/config.json`, `~/.gemini/antigravity-cli/settings.json` |

- Only the settings needed for the connection change. Your other settings, comments and their order stay as they are.
- By default, the wizard removes the top-level `model` setting from `config.toml` so Codex can choose its own model. If you select a specific model, the wizard saves it there, and suggests keeping it the next time you run it.
- If a shell startup file or the Windows user environment sets a variable that would affect the new setup, the wizard lists it and turns it off only if you agree.
- Original files, the change record, the Codex key and the import file for the Claude desktop app are kept in `~/.config/lingqu/`, or `%APPDATA%\lingqu` on Windows.
- Restoring keeps any setting you changed yourself afterwards. If it is one the wizard had written, or the file is gone, the backup of the original stays too, and the wizard tells you where it is.
- The wizard cannot change settings you have imported into the Claude desktop app. To stop using them, delete them in the app under Developer → Configure Third-Party Inference….

## Claude Code permissions

The wizard turns off Claude Code's auto mode and then lets you choose:

- **Don't ask** (recommended): Claude Code runs commands and changes or deletes files without asking you. Use it only in projects you trust, and commit to git first.
- **Ask every time**: it asks before running commands and changing files.

Claude Code always asks when it runs as root. Antigravity CLI is set to ask you for approval. Codex sends its approval requests to you instead of an automatic reviewer; an `approval_policy` or sandbox you set earlier stays as it is.

## Keys and network

- Your key stays on your computer and is sent only to `api.lingqu.io`.
- If your terminal sets `ANTHROPIC_API_KEY`, Claude Code sends it along. The wizard writes an empty value for it in Claude Code's settings.
- The install script downloads the program from this repository's GitHub release page. It contains the SHA-256 of every file and installs nothing that does not match.
- When you connect from mainland China, the wizard downloads Claude Code and Codex from an npm mirror there. These are the same programs the vendors publish to npm. The wizard checks npm's signature and the SHA-512, and installs nothing that does not match. `lingqu.io` tells from your connection whether you are in mainland China. Antigravity CLI is not published to npm, so it still comes from the official installer.
- After the import, the Claude desktop app goes through Lingqu instead of the Claude account you signed in with. On first use it downloads components from `downloads.claude.ai`, which may be unreachable from mainland China.
- When you open the wizard, it reads the same install script from `lingqu.io` to see whether there is a newer version. It runs the script only if you agree to update or run `lingqu update` yourself. The download and the check are the same as when you installed.
- GitHub Actions builds the programs on the release page in this repository. You can check the installed one yourself:

  ```sh
  gh attestation verify ~/.local/bin/lingqu --repo lingqu-io/lingqu-setup
  ```

## Update

If there is a newer version, the wizard asks whether you want to update. You can skip it. You can also update yourself:

```sh
lingqu update
```

This replaces only the wizard itself and leaves your settings alone. If there is no newer version, nothing changes. On Windows the old program is moved to the temporary folder and deleted the next time you update or uninstall.

Version 1.2.0 and earlier do not ask. Version 1.0.0 does not have this command either: to update it, run the install command at the top again.

## Uninstall

```sh
lingqu uninstall
```

Once you confirm, the wizard goes back to the settings you had before Lingqu and then deletes itself. The clients are not uninstalled. If a file cannot be restored, the wizard says why and stays installed, so you can fix the problem and run the command again.

Windows cannot delete a running program, so there the program is moved to the temporary folder. The wizard shows where it is, and you can delete it at any time.

Version 1.0.0 does not have this command. Run `lingqu restore`, then delete `~/.local/bin/lingqu`, or `%USERPROFILE%\.local\bin\lingqu.exe` on Windows.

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

If something doesn't work, see the [guide](https://lingqu.io/guide?utm_source=github&utm_medium=readme&utm_campaign=setup).

## License

The source is public so that you can read, build and check it, but this is not open-source software. You may use it to connect your own clients to Lingqu, and modify it yourself for that purpose. Without written permission you may not use it to connect to other services, use it in a product that competes with Lingqu, or republish it, modified or not. See the [license](LICENSE) for the full terms and [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) for the third-party components.
