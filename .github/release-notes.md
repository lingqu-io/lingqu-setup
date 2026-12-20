macOS / Linux

```sh
curl -fsSL https://lingqu.io/setup.sh | sh
```

Windows (PowerShell)

```powershell
irm https://lingqu.io/setup.ps1 | iex
```

Each file was built by this repository's release workflow. To check a download:

```sh
gh attestation verify lingqu_darwin_arm64 --repo lingqu-io/lingqu-setup
```
