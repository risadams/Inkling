<#
.SYNOPSIS
    Builds Inkling for development and launches it.

.DESCRIPTION
    Checks the tools, builds a development build (wails3 task build DEV=true: the frontend,
    the bindings and the Go app, with the web inspector), and starts bin\inkling.exe.

    Inkling runs one copy at a time: launching it while another copy runs only brings the
    running one forward, and the new build doesn't start. The script says so and stops,
    unless -Restart is given, which quits the running copy first.

.PARAMETER Dev
    Runs `wails3 dev` instead: the app with the frontend reloading as its files change.
    Stop it with Ctrl+C.

.PARAMETER Restart
    Stops a running Inkling before launching the new build.

.PARAMETER NoLaunch
    Builds, and doesn't launch.

.EXAMPLE
    ./run-dev.ps1
    ./run-dev.ps1 -Restart
    ./run-dev.ps1 -Dev
#>
[CmdletBinding()]
param(
    [switch]$Dev,
    [switch]$Restart,
    [switch]$NoLaunch
)

$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot

function Assert-Command([string]$Name, [string]$Hint) {
    if (-not (Get-Command $Name -ErrorAction SilentlyContinue)) {
        throw "$Name isn't on the PATH. $Hint"
    }
}

Assert-Command go 'Install Go: https://go.dev/dl/'
Assert-Command npm 'Install Node.js: https://nodejs.org/'

# Wails is pinned to the version go.mod names (ADR 0001); the build refuses any other wails3.
$pinned = (go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3).Trim()
$install = "go install github.com/wailsapp/wails/v3/cmd/wails3@$pinned"
Assert-Command wails3 "Install it with: $install"
$found = (& wails3 version 2>&1 | Out-String).Trim()
if ($found -ne $pinned) {
    throw "The wails3 on the PATH is '$found', not $pinned, the version go.mod pins. Install it with: $install"
}

if ($Dev) {
    Write-Host 'Running wails3 dev: Ctrl+C stops it.' -ForegroundColor Cyan
    wails3 dev -config ./build/config.yml
    exit $LASTEXITCODE
}

$exe = Join-Path $PSScriptRoot 'bin\inkling.exe'
$running = Get-Process -Name inkling -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and ((Resolve-Path -LiteralPath $_.Path).Path -eq $exe) }
if ($running -and -not $NoLaunch) {
    if (-not $Restart) {
        throw "Inkling is running from $exe. Quit it from the tray, or run ./run-dev.ps1 -Restart to stop it first."
    }
    Write-Host 'Stopping the running Inkling...' -ForegroundColor Yellow
    $running | Stop-Process
    $running | Wait-Process -Timeout 15 -ErrorAction SilentlyContinue
}

Write-Host 'Building a development build...' -ForegroundColor Cyan
wails3 task build DEV=true
if ($LASTEXITCODE -ne 0) { throw "The build failed (exit code $LASTEXITCODE)." }
if (-not (Test-Path -LiteralPath $exe)) { throw "The build finished, but $exe isn't there." }

if ($NoLaunch) {
    Write-Host "Built $exe" -ForegroundColor Green
    exit 0
}
Write-Host "Launching $exe" -ForegroundColor Green
Start-Process -FilePath $exe -WorkingDirectory $PSScriptRoot
