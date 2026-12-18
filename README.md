# rimworld-go

[![CodSpeed](https://img.shields.io/endpoint?url=https://codspeed.io/badge.json)](https://app.codspeed.io/arxdsilva/rimworld-go?utm_source=badge)

**Land on a world you generated. Keep a handful of people alive. See how long it lasts.**

A colony simulation inspired by RimWorld, written in Go with Ebitengine, with all-original Blender-rendered art. No proprietary RimWorld code, art or data.

**[Download for Windows, macOS and Linux](https://github.com/arxdsilva/rimworld-go/releases/latest)**

<p align="center"><img src="docs/clips/lategame.webp" width="100%"
alt="Late game: a stone compound in autumn rain, fields at every stage, a raid met at the sandbags, and a graveyard"></p>

### One colony, one bad season

- A wolf pack comes in with the first snow, and your only doctor is in bed with the flu.
- You mine into a sealed vault: good loot, a row of sleeper caskets, and hive insects waking in the dark.
- Raiders dig in for a siege while someone carries a bleeding friend to a hospital bed.

## What you do

<table>
  <tr>
    <td width="50%"><img src="docs/clips/building.webp" width="100%" alt="The first hut going up from its blueprint"><br>
      <b>Build it.</b> Mine, cut, wall and roof from the Architect menu, and watch haulers feed each blueprint.</td>
    <td width="50%"><img src="docs/clips/turret.webp" width="100%" alt="Two powered sentry turrets open fire as a raid reaches the house"><br>
      <b>Hold the line.</b> Sandbags, spike traps and powered turrets against raids that grow with your wealth.</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/clips/medical.webp" width="100%" alt="A colonist bleeding from deep cuts is carried to a hospital bed and tended"><br>
      <b>Patch them up.</b> Wounds bleed by body part, six diseases race immunity, and doctors operate in a hospital bed.</td>
    <td width="50%"><img src="docs/clips/zoo.webp" width="100%" alt="All 61 animal species, penned and named"><br>
      <b>61 animal species.</b> Tame, pen, hunt or flee them: livestock, predators, pets, birds, reptiles and hive insects.</td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/clips/shadows.webp" width="100%" alt="A house and its fields from morning into night, the shadows swinging as the light fades"><br>
      <b>A world that moves.</b> Sun, moon and shadows, seasons, rain and snow, grass that waves in the wind.</td>
    <td width="50%"><img src="docs/clips/bigmap.webp" width="100%" alt="A 500x500 map at 3x speed, zoomed all the way out, with the minimap showing the land left"><br>
      <b>Room to grow.</b> Maps up to 500×500 tiles. A grown colony held 117 fps on average (1% low 68) over ten minutes at 3× speed on an Apple M3 Pro,
      at about 0.7 ms per simulation tick.</td>
  </tr>
</table>

More clips and stills are in the [gallery](https://github.com/arxdsilva/rimworld-go/blob/main/docs/GALLERY.md).

## Start playing

Download the installer for your system from [Releases](https://github.com/arxdsilva/rimworld-go/releases/latest):

- **macOS 13 or later:** open `rimworld-go-<version>-macos.dmg` and drag rimworld-go to Applications. The build is unsigned: if macOS won't open it, go to System Settings → Privacy & Security and click **Open Anyway**.
- **Windows 10 or 11:** run `rimworld-go-<version>-windows-setup.exe`. It installs for your user only, without administrator rights. If SmartScreen warns about an unknown publisher, click **More info** → **Run anyway**.
- **Linux:** run the AppImage after `chmod +x rimworld-go-*.AppImage`, or install the `.deb` (`sudo apt install ./rimworld-go-*.deb`) or the `.rpm` (`sudo dnf install ./rimworld-go-*.rpm`).

Each release also has a portable archive per system: unpack it and run `rimworld-go`, keeping the `assets` folder next to it. If the game can't find its files, `rimworld-go -selfcheck` prints where it looked.

You need 64-bit Windows, macOS or Linux, 6 GB of RAM or more (8 GB recommended), and a GPU with Metal, DirectX 11 or OpenGL drivers.
To build from source, install Go 1.27.5 or later (see `go.mod`) and run `go run ./cmd/game`.

## First five minutes

- **Camera:** WASD or arrows pan, the wheel or PgDn / PgUp zoom.
- **Time:** Space pauses, 1 / 2 / 3 set the speed.
- **Select:** click a colonist, Shift+click to add, drag a box.
- **Draft:** R drafts or undrafts, then right-click to give orders.
- **Build:** Tab opens the Architect.

Every key can be changed in Options › Controls.

## Go deeper

- [What works today](https://github.com/arxdsilva/rimworld-go/blob/main/docs/FEATURES.md): the full feature list.
- [Playing](https://github.com/arxdsilva/rimworld-go/blob/main/docs/PLAYING.md): all controls, system requirements, sound and settings.
- [Gallery](https://github.com/arxdsilva/rimworld-go/blob/main/docs/GALLERY.md): every clip and still.
- [Developing](https://github.com/arxdsilva/rimworld-go/blob/main/docs/DEVELOPING.md): build, test, profile, refresh media and sound, release.

## Your data

- Release builds send usage data to the project's website: game start, heartbeat and close, version, OS and CPU, plus random install and launch IDs.
- Options › Gameplay › Share detailed usage data turns off the detailed part (RAM, screen size, graphics quality, colony settings, frame rate).
- Release builds also ask GitHub for the latest release at start, which the switch does not affect. Builds you make yourself send nothing.

Full list of what is and isn't sent: [privacy](https://github.com/arxdsilva/rimworld-go/blob/main/docs/PRIVACY.md).

## License

- **Code:** [GPL-3.0](LICENSE) (GPL-3.0-only), Copyright (C) 2026 Arthur Rodrigues Xavier da Silva. If you distribute a game or tool built on it, ship its full source under GPL-3.0 too.
- **Art and audio:** not under the GPL. You may share them only as part of unmodified rimworld-go builds; see [`ASSETS-LICENSE.md`](ASSETS-LICENSE.md).
- **Closed-source games:** to ship one built on rimworld-go, buy a commercial license; see [`COMMERCIAL-LICENSING.md`](COMMERCIAL-LICENSING.md).
- **Contributors:** sign the [Contributor License Agreement](CLA.md) before your first pull request is merged; see [`CONTRIBUTING.md`](CONTRIBUTING.md).
- Third-party parts keep their own licenses: [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).

rimworld-go is inspired by RimWorld. It is not affiliated with, endorsed by or connected to Ludeon Studios or RimWorld.

## Credits and contributing

Normal maps are generated with a Go port of
[spritefusion-sprite-normals](https://github.com/Hugo-Dz/spritefusion-sprite-normals) by Hugo Duprez (MIT); see [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).

Read [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`AGENTS.md`](AGENTS.md) before changing code. `AGENTS.md` sets the rules: hexagonal architecture, and a headless, deterministic domain.
Specs live in [`.agents/README.md`](.agents/README.md), and the art pipeline is documented in [`assets/AGENTS.md`](assets/AGENTS.md).
