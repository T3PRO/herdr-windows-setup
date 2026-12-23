# Herdr Personal Setup for Windows

This installer applies a custom Herdr and Windows Terminal setup for the current user. It
includes [upstream Herdr 0.9.5](https://github.com/herdrdev/herdr/releases/tag/v0.9.5), a
Windows Terminal profile, 19 monospace font families, Start menu shortcuts, and a small theme
picker. It keeps the existing Herdr configuration and backs it up before editing the managed
theme section.

## Install

Use 64-bit Windows 10 version 1809 or newer. Download `HerdrSetup.exe` and `SHA256SUMS`
from the [latest release](https://github.com/T3PRO/herdr-windows-setup/releases/latest).
The installer is unsigned. Compare its hash with the line in `SHA256SUMS` before running it:

```powershell
Get-FileHash .\HerdrSetup.exe -Algorithm SHA256
Get-Content .\SHA256SUMS
```

Open `HerdrSetup.exe`, choose the components, then open **Herdr** or **Herdr Appearance**
from the Start menu. Administrator rights are unnecessary for the per-user installation.
From PowerShell you can also use:

```powershell
.\HerdrSetup.exe /S
.\HerdrSetup.exe /S /nofonts /noagents
```

Supported options include `/nofonts`, `/nolook`, `/noherdr`, `/noagents`,
`/nostartmenu`, `/desktop`, and `/nowt`. Use `HerdrSetup.exe /uninstall` or
**Herdr (my setup)** in Windows Settings to remove the custom tools, fonts, shortcuts,
and terminal fragment. Herdr and its configuration remain available.

## What it installs

| Component | Location |
| --- | --- |
| Launcher, theme tool, icons and component licenses | `%LOCALAPPDATA%\Programs\HerdrSetup` |
| Theme and preferences | `%APPDATA%\herdr` |
| Windows Terminal fragment | `%LOCALAPPDATA%\Microsoft\Windows Terminal\Fragments\HerdrSetup` |
| User fonts | `%LOCALAPPDATA%\Microsoft\Windows\Fonts` |

## Build from source

On Linux x86-64 with Go 1.27 and Bash:

```sh
git clone https://github.com/T3PRO/herdr-windows-setup.git
cd herdr-windows-setup
./build.sh
```

The script runs the host Go tests, builds the Windows tools, and packages the installer
at `dist/HerdrSetup.exe` with `dist/SHA256SUMS`. Set `GO=/path/to/go/bin/go` if
Go is outside your PATH. The source tree includes the pinned upstream Windows ZIP and the
assets used in the installer. To regenerate the icon resources, run
`go-winres make --in winres/winres.json --out src/cmd/herdrwin/rsrc --arch amd64`.

Upstream Herdr keeps its [Apache 2.0 license](payload/herdr/LICENSE). Font attributions
and terms are under [payload/fonts](payload/fonts/FONT-LICENSES.txt).
