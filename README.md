# SimForever — WoW: Forever Sim Calculator & Addon (v0.4 Beta)

**Live Web Calculator:** https://bloodpox.github.io/SimForever/  
*(Runs 100% client-side in your browser via WebAssembly — no installs required!)*

## Features
- **All 9 Classes / 20 DPS Specs** powered by the [WoWSims Forever](https://github.com/wowsims/forever) calculation engine (MIT).
- **4 Calibrated Encounter Profiles:** Baseline (1T), **The Wild King** (ST + Periodic Add), **Council of Thorns** (4-Target Cleave), and **Elder Minderel** (Add-Heavy Waves).
- **All 7 Gear Sources:** Raids (Onyxia's Lair, Barrow Deeps, Hyjal Summit), Dungeons, Quests, Reputation, PvP, Crafted, and Vendor with unique-item and set-bonus handling.
- **Exact WoW Forever Talent Detection & Export:** Rank-invariant `C_Traits` `definitionId` matching across all 9 classes, automatic spec detection from the highest-point tree, and full allocated-talent breakdown drawer.
- **Companion In-Game Addon (`/sim`):**
  - **My Gear** & **Find Raid Upgrades** tabs with 18×18 item icons, hover tooltips, shift-click item links, and raid/all-source filters.
  - **Bag Upgrade Arrows:** Automatic green upward arrows inside combined and individual bags with raid hit-cap discounting.
  - **Draggable Minimap Button:** Left-click to open, right-click to quick export, `/sim minimap` to toggle.
  - **Weights Tab:** View and edit EP weights with visual priority bars in game.
  - **Gilded Obsidian UI** matching the web calculator.

## Quick Start
1. Download `SimForever-0.4.0-beta.zip` from [Releases](https://github.com/bloodpox/SimForever/releases) (or CurseForge) and extract `SimForever` into `World of Warcraft\_forever_\Interface\AddOns\`.
2. In game, type `/sim` → **Export** and copy the JSON export.
3. Paste into **https://bloodpox.github.io/SimForever/**, choose your encounter profile and gear sources, and click **Run Full Analysis**.
4. Copy the generated `SF1:...` string back into `/sim` → **Import**.

## Slash Commands
- `/sim` — Toggle window
- `/sim gear` / `/sim upgrades` / `/sim export` / `/sim import` / `/sim weights`
- `/sim minimap` — Show/hide minimap button
- `/sim spec <name|auto>` — Override spec or restore live talent auto-detection
- `/sim status` — Print active spec, baseline DPS, and upgrade counts

## Credits & Licensing
- **Simulation Engine:** [WoWSims Forever](https://github.com/wowsims/forever) (MIT License)
- **Mechanics Cross-Checks:** [Ask Mr. Robot Forever Mechanics](https://www.askmrrobot.com/forever/mechanics) (CC BY 4.0)
- **SimForever Code & UI:** MIT License — 100% original addon and web UI code.
