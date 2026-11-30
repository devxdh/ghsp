$ErrorActionPreference = "Stop"

$Repo = if ($env:GHSP_REPO) { $env:GHSP_REPO } else { "devxdh/ghsp" }
$Arch = if ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture -eq [System.Runtime.InteropServices.Architecture]::Arm64) { "arm64" } else { "amd64" }
$Asset = "ghsp-windows-$Arch.exe"
$BaseUrl = "https://github.com/$Repo/releases/latest/download"

$InstallDir = Join-Path $env:LOCALAPPDATA "ghsp\bin"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("ghsp-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null

try {
    $BinTmp = Join-Path $TmpDir "ghsp.exe"
    $SumTmp = Join-Path $TmpDir "checksums.txt"

    Write-Host "Downloading $Asset from $Repo..."
    Invoke-WebRequest -Uri "$BaseUrl/$Asset" -OutFile $BinTmp
    Invoke-WebRequest -Uri "$BaseUrl/checksums.txt" -OutFile $SumTmp

    $Line = Get-Content $SumTmp | Where-Object { $_ -match "\s+$Asset$" } | Select-Object -First 1
    if ($Line) {
        $Expected = ($Line -split "\s+")[0].ToLower()
        $Actual = (Get-FileHash -Path $BinTmp -Algorithm SHA256).Hash.ToLower()
        if ($Expected -ne $Actual) {
            throw "Checksum verification failed for $Asset"
        }
    }

    $TargetBin = Join-Path $InstallDir "ghsp.exe"
    Move-Item -Force $BinTmp $TargetBin

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if ($UserPath -notlike "*$InstallDir*") {
        [Environment]::SetEnvironmentVariable("Path", "$UserPath;$InstallDir", "User")
        $env:Path = "$env:Path;$InstallDir"
    }

    # Best-effort PowerShell completion setup
    $CompLine = 'ghsp completion powershell | Out-String | Invoke-Expression'
    if ($PROFILE) {
        $ProfileDir = Split-Path -Parent $PROFILE
        if ($ProfileDir) { New-Item -ItemType Directory -Force -Path $ProfileDir | Out-Null }
        if (-not (Test-Path $PROFILE) -or -not (Select-String -Path $PROFILE -SimpleMatch "ghsp completion powershell" -Quiet)) {
            Add-Content -Path $PROFILE -Value "`n$CompLine"
        }
    }

    Write-Host "Installed ghsp to $TargetBin (with PowerShell completion)"
} finally {
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $TmpDir
}
