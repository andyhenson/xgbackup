$ErrorActionPreference = "Stop"
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$exe = Join-Path $here "xgbackup-sync.exe"
if (-not (Test-Path $exe)) {
    Write-Error "xgbackup-sync.exe was not found next to install.ps1"
}
$dest = Join-Path $env:LOCALAPPDATA "xgbackup"
New-Item -ItemType Directory -Force -Path $dest | Out-Null
Copy-Item -Force $exe (Join-Path $dest "xgbackup-sync.exe")
Write-Output "Installed to $dest\xgbackup-sync.exe"
Write-Output "Open the menu with:"
Write-Output "  & `"$dest\xgbackup-sync.exe`" menu"
