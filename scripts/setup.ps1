# Installs the Lingqu setup wizard (Claude Code, Codex, Antigravity CLI) on Windows and starts it.
# Verifies SHA-256 against pinned release checksums before installing.
#   irm https://lingqu.io/setup.ps1 | iex

# Runs in its own scope, so nothing is left behind in the user's session.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    # Filled in by scripts/pin.sh for each release. The download must match these
    # checksums, so a damaged or swapped file is never installed.
    $version = '@VERSION@'
    $sums = @{
        amd64 = '@windows_amd64@'
        arm64 = '@windows_arm64@'
    }

    $arch = if (($env:PROCESSOR_ARCHITEW6432, $env:PROCESSOR_ARCHITECTURE) -contains 'ARM64') { 'arm64' } else { 'amd64' }
    $url = "https://github.com/lingqu-io/lingqu-setup/releases/download/v$version/lingqu_windows_$arch.exe"

    # The clients' own installers use this folder too, so one PATH entry serves them all.
    $dir = Join-Path $HOME '.local\bin'
    $exe = Join-Path $dir 'lingqu.exe'
    $tmp = Join-Path $dir "lingqu.$PID.tmp"
    New-Item -ItemType Directory -Force -Path $dir | Out-Null
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
        try { Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $tmp }
        catch { throw "Download failed; check that you can reach github.com: $url" }
        if ((Get-FileHash -Algorithm SHA256 -LiteralPath $tmp).Hash -ne $sums[$arch]) {
            throw 'The download does not match its checksum; nothing was installed.'
        }
        Move-Item -Force -LiteralPath $tmp -Destination $exe
    }
    finally {
        if (Test-Path -LiteralPath $tmp) { Remove-Item -Force -LiteralPath $tmp }
    }

    # Read and write the raw value: expanding it would freeze entries such as %USERPROFILE%.
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    $path = [string]$key.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    $entries = @($path -split ';' | Where-Object { $_ })
    if (-not ($entries | Where-Object { [Environment]::ExpandEnvironmentVariables($_).TrimEnd('\') -eq $dir })) {
        $key.SetValue('Path', (($entries + $dir) -join ';'), 'ExpandString')
        # Setting any variable through .NET tells open programs that the environment changed.
        [Environment]::SetEnvironmentVariable('LINGQU_SETUP', $null, 'User')
        Write-Host "Added $dir to PATH"
    }
    $key.Close()

    if ([Environment]::UserInteractive -and -not [Console]::IsOutputRedirected) { & $exe }
    else { Write-Host 'Installed lingqu (SHA-256 verified). Open a new terminal and run: lingqu' }
}
