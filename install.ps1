# tersa installer for Windows (PowerShell 5.1 or later).
#
#   irm https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.ps1 | iex
#
# Environment: TERSA_VERSION (default latest), TERSA_INSTALL_DIR
# (default %LOCALAPPDATA%\Programs\tersa), TERSA_INSTALL_ARGS (e.g. "--no-hook").
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$repo = 'SaulNapoles/tersa'
$version = if ($env:TERSA_VERSION) { $env:TERSA_VERSION } else { 'latest' }
$dir = if ($env:TERSA_INSTALL_DIR) { $env:TERSA_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\tersa' }
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$asset = "tersa-windows-$arch.exe"
$base = if ($version -eq 'latest') { "https://github.com/$repo/releases/latest/download" } else { "https://github.com/$repo/releases/download/$version" }

New-Item -ItemType Directory -Force -Path $dir | Out-Null
$exe = Join-Path $dir 'tersa.exe'
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("tersa-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    # empty when piped into iex, and Join-Path doesn't accept that
    $local = if ($PSScriptRoot) { Join-Path $PSScriptRoot "dist\$asset" }
    if ($local -and (Test-Path $local)) {
        Write-Host "Using local build $local"
        Copy-Item $local "$tmp\tersa.exe"
        $sums = Join-Path $PSScriptRoot 'dist\SHA256SUMS'
    } else {
        Write-Host "Downloading $asset ($version)..."
        Invoke-WebRequest "$base/$asset" -OutFile "$tmp\tersa.exe" -UseBasicParsing
        Invoke-WebRequest "$base/SHA256SUMS" -OutFile "$tmp\SHA256SUMS" -UseBasicParsing
        $sums = "$tmp\SHA256SUMS"
    }
    $line = Get-Content $sums | Where-Object { $_ -match " $([Regex]::Escape($asset))$" } | Select-Object -First 1
    # not Get-FileHash: Windows PowerShell doesn't find it when PowerShell 7 started it
    $sha = [Security.Cryptography.SHA256]::Create()
    $got = [BitConverter]::ToString($sha.ComputeHash([IO.File]::ReadAllBytes((Join-Path $tmp 'tersa.exe')))) -replace '-', ''
    if (-not $line -or ($line -split '\s+')[0] -ne $got) {
        throw "$asset doesn't match its checksum in SHA256SUMS, or has none; not installing"
    }
    Move-Item -Force "$tmp\tersa.exe" $exe
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
try { Unblock-File $exe } catch { Write-Verbose "$_" } # only Windows needs it
Write-Host "Installed $(& $exe version) to $exe"

$userPath = "$([Environment]::GetEnvironmentVariable('Path', 'User'))" # it can be missing
if (-not (($userPath -split ';') -contains $dir)) {
    [Environment]::SetEnvironmentVariable('Path', (($userPath.TrimEnd(';') + ";$dir").TrimStart(';')), 'User')
    Write-Host "Added $dir to your PATH (open a new terminal to use it)."
}
$env:Path = "$env:Path;$dir"

$installArgs = @()
if ($env:TERSA_INSTALL_ARGS) { $installArgs = $env:TERSA_INSTALL_ARGS -split '\s+' }
& $exe install @installArgs
