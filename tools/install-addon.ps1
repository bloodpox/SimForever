param(
  [Parameter(Mandatory = $false)]
  [string]$AddOnsDir = ""
)

$ErrorActionPreference = "Stop"
$src = "e:\SimPoxx\addon\SimForever"

if (-not $AddOnsDir) {
  $candidates = @(
    "C:\World of Warcraft\_forever_\Interface\AddOns",
    "C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns",
    "D:\World of Warcraft\_forever_\Interface\AddOns",
    "E:\World of Warcraft\_forever_\Interface\AddOns"
  )
  foreach ($c in $candidates) {
    if (Test-Path $c) { $AddOnsDir = $c; break }
  }
}

if (-not $AddOnsDir -or -not (Test-Path $AddOnsDir)) {
  Write-Host "Pass your WoW Forever AddOns path explicitly, e.g.:"
  Write-Host "  .\tools\install-addon.ps1 -AddOnsDir 'C:\Program Files (x86)\World of Warcraft\_forever_\Interface\AddOns'"
  exit 1
}

$dest = Join-Path $AddOnsDir "SimForever"
if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }
Copy-Item -Recurse -Path $src -Destination $dest
Write-Host "Installed SimForever addon to: $dest"
