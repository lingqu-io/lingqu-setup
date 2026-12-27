# Runs setup.ps1 against files built here instead of a published release.
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')
$work = Join-Path ([IO.Path]::GetTempPath()) "lingqu-test-$PID"
New-Item -ItemType Directory "$work/v0.0.1" | Out-Null
$env:CGO_ENABLED = '0'
go build -tags fakegateway -trimpath -buildvcs=false -ldflags '-s -w -X main.version=0.0.1' -o "$work/v0.0.1/lingqu_windows_amd64.exe" .
if ($LASTEXITCODE) { throw 'build failed' }
$sum = (Get-FileHash "$work/v0.0.1/lingqu_windows_amd64.exe").Hash.ToLower()
$server = Start-Process python -ArgumentList '-m', 'http.server', '18990', '--bind', '127.0.0.1', '--directory', "`"$work`"" -PassThru -WindowStyle Hidden
try {
    for ($i = 0; $i -lt 100; $i++) {
        try { $c = [Net.Sockets.TcpClient]::new('127.0.0.1', 18990); $c.Close(); break } catch { Start-Sleep -Milliseconds 100 }
    }
    $script = (Get-Content -Raw scripts/setup.ps1).Replace('@VERSION@', '0.0.1').Replace('https://github.com/lingqu-io/lingqu-setup/releases/download', 'http://127.0.0.1:18990')
    $exe = Join-Path $HOME '.local\bin\lingqu.exe'

    $refused = $false
    try { $script.Replace('@windows_amd64@', '0' * 64) | Invoke-Expression } catch { $refused = "$_" -match 'does not match its checksum' }
    if (-not $refused -or (Test-Path $exe)) { throw 'a changed file was not refused' }

    # Output goes to a pipe here, so the wizard itself does not start.
    $good = Join-Path $work 'setup.ps1'
    Set-Content $good $script.Replace('@windows_amd64@', $sum)
    foreach ($run in 1, 2) {
        powershell -NoProfile -ExecutionPolicy Bypass -File $good | Out-Host
        if ($LASTEXITCODE) { throw 'setup failed' }
    }
    if ((& $exe version) -ne 'lingqu 0.0.1') { throw 'wrong version' }
    $entries = [Environment]::GetEnvironmentVariable('Path', 'User') -split ';' | Where-Object { $_ -eq (Split-Path $exe) }
    if (@($entries).Count -ne 1) { throw 'PATH entry is missing or repeated' }
    if (Get-ChildItem (Split-Path $exe) -Filter '*.tmp') { throw 'temporary file left behind' }

    # An older program updates itself with the script the website serves.
    go build -tags fakegateway -ldflags '-X main.version=0.0.0' -o $exe .
    if ($LASTEXITCODE) { throw 'build failed' }
    & $exe update | Out-Host
    if ($LASTEXITCODE -or (& $exe version) -ne 'lingqu 0.0.1') { throw 'update failed' }

    # Agreeing to the update in the wizard installs it and opens the new version.
    go build -tags fakegateway -ldflags '-X main.version=0.0.0' -o $exe .
    if ($LASTEXITCODE) { throw 'build failed' }
    cmd /c "(echo 1& echo 1)| $exe --plain" | Out-Host
    if ($LASTEXITCODE -or (& $exe version) -ne 'lingqu 0.0.1') { throw 'update from the wizard failed' }

    # Through cmd: Windows PowerShell may send a byte order mark ahead of piped text.
    cmd /c "echo 1| $exe --plain uninstall" | Out-Host
    if ($LASTEXITCODE -or (Test-Path $exe)) { throw 'uninstall left the program behind' }
    Write-Host 'setup.ps1: ok'
}
finally {
    Stop-Process $server
}
