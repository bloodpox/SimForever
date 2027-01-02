param(
  [string]$Version = "0.4.0-beta"
)

$ErrorActionPreference = "Stop"
$RepoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$AddonSrc = Join-Path $RepoRoot "addon\SimForever"
$DistDir = Join-Path $RepoRoot "dist"
$StageRoot = Join-Path $DistDir "_stage"
$StageAddon = Join-Path $StageRoot "SimForever"
$ZipPath = Join-Path $DistDir "SimForever-$Version.zip"

if (Test-Path $StageRoot) { Remove-Item -Recurse -Force $StageRoot }
New-Item -ItemType Directory -Force -Path $StageAddon | Out-Null

# Copy addon files excluding tests/
Get-ChildItem -Path $AddonSrc -Recurse | ForEach-Object {
  $rel = $_.FullName.Substring($AddonSrc.Length).TrimStart('\', '/')
  if ($rel -match '^tests(\\|$)') { return }
  $target = Join-Path $StageAddon $rel
  if ($_.PSIsContainer) {
    New-Item -ItemType Directory -Force -Path $target | Out-Null
  } else {
    $parent = Split-Path -Parent $target
    if (-not (Test-Path $parent)) { New-Item -ItemType Directory -Force -Path $parent | Out-Null }
    Copy-Item -Path $_.FullName -Destination $target -Force
  }
}

# Include MIT LICENSE & README.txt inside the packaged addon folder
$licenseText = @"
MIT License

Copyright (c) 2027 bloodpox (SimForever)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
"@
Set-Content -Path (Join-Path $StageAddon "LICENSE") -Value $licenseText -Encoding UTF8

$readmeText = @"
SimForever v$Version (WoW: Forever Addon)
=========================================

Web Calculator: https://bloodpox.github.io/SimForever/
Source & Issues: https://github.com/bloodpox/SimForever

Usage
-----
1. Type /sim (or click the minimap button) to open SimForever.
2. Open the Export tab, copy your JSON character export (Ctrl+C).
3. Paste into https://bloodpox.github.io/SimForever/, choose an encounter
   profile and gear sources, and click Run Full Analysis.
4. Copy the generated SF1:... string back into /sim -> Import.
5. View upgrades in My Gear, Find Raid Upgrades, item tooltips, and green
   upward arrows inside your bags.

Slash Commands
--------------
  /sim              Toggle SimForever window
  /sim gear         Open My Gear tab
  /sim upgrades     Open Find Raid Upgrades tab
  /sim export       Open Export tab
  /sim import       Open Import tab
  /sim weights      Open Weights tab
  /sim minimap      Show/hide minimap button
  /sim spec <name>  Override spec (or '/sim spec auto' for live detection)
  /sim status       Print active spec, baseline DPS, and upgrade counts

Powered by WoWSims Forever (MIT) and Ask Mr. Robot Forever Mechanics (CC BY 4.0).
"@
Set-Content -Path (Join-Path $StageAddon "README.txt") -Value $readmeText -Encoding UTF8

if (Test-Path $ZipPath) { Remove-Item -Force $ZipPath }
Add-Type -AssemblyName System.IO.Compression.FileSystem
[System.IO.Compression.ZipFile]::CreateFromDirectory($StageRoot, $ZipPath)

# Verify contents
$zip = [System.IO.Compression.ZipFile]::OpenRead($ZipPath)
Write-Host "Created CurseForge package: $ZipPath ($((Get-Item $ZipPath).Length) bytes)"
$zip.Entries | Sort-Object FullName | ForEach-Object { Write-Host "  $($_.FullName)" }
$zip.Dispose()

Remove-Item -Recurse -Force $StageRoot

# Generate ready-to-paste CurseForge release notes
$notes = @"
# SimForever v$Version — Beta Release

**Companion Web Calculator:** https://bloodpox.github.io/SimForever/

## Highlights
- **WoWSims Forever Simulation Engine:** Full 9-class / 20-DPS-spec support running 100% client-side in your browser via WebAssembly — no installs required.
- **4 Encounter Profiles:** Baseline (1T), The Wild King (ST + Periodic Add), Council of Thorns (4-Target Cleave), and Elder Minderel (Add-Heavy Waves).
- **Accurate WoW Forever Talent Detection & Export:** Rank-invariant `C_Traits` `definitionId` matching across all 9 classes, automatic spec detection from the highest-point tree, and full allocated-talent breakdown export.
- **In-Game v0.4 (Beta) Addon (`/sim`):**
  - **My Gear** & **Find Raid Upgrades** tabs with 18x18 item icons, hover tooltips, shift-click item links, and raid/all-source filtering.
  - **Bag Upgrade Arrows:** Automatic green upward arrows inside combined and individual bags with raid hit-cap discounting and unique-item awareness.
  - **Minimap Button:** Draggable minimap icon (left-click to open, right-click to quick export, `/sim minimap` to toggle).
  - **Weights Tab:** View and fine-tune EP weights with visual priority bars right in game.
  - **Gilded Obsidian UI:** Original dark-obsidian and burnished-gold design matching the web calculator.

## Quick Start
1. Extract `SimForever` into `World of Warcraft\_forever_\Interface\AddOns\`.
2. In game, type `/sim` → **Export** and copy the JSON.
3. Paste into https://bloodpox.github.io/SimForever/ and click **Run Full Analysis**.
4. Copy the `SF1:` string back into `/sim` → **Import**.

*Powered by WoWSims Forever (MIT) with formula cross-checks from Ask Mr. Robot Forever Mechanics (CC BY 4.0).*
"@
Set-Content -Path (Join-Path $DistDir "CURSEFORGE_RELEASE_NOTES.md") -Value $notes -Encoding UTF8
Write-Host "Wrote release notes: $(Join-Path $DistDir 'CURSEFORGE_RELEASE_NOTES.md')"
