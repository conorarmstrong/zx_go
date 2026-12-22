# Bundled component: ZX Spectrum Next boot code (`tbblue_loader_30205.rom`)

zx_go embeds one Spectrum Next binary, at
`pkg/roms/data/tbblue_loader_30205.rom` (8192 bytes).

## What it is

The 8 KB of Z80 code the Spectrum Next core runs first at power-on. It
initialises the machine, loads the firmware (`TBBLUE.FW`) from the SD card and
hands over. It is data to zx_go: the emulated Z80 runs it.

The file is `boot-30204.bin`, unmodified, from `tbblue.zip` in the official
core repository:

- <https://gitlab.com/SpectrumNext/ZX_Spectrum_Next_FPGA>, branch `30205`,
  `cores/zxnext/src/rom/tbblue.zip` (commit `228cf78`, "versioned bootrom code
  for emulators")
- SHA-256 `33f04fd104eb428eff1afe18854e3fc232019a20948ce8efed01f04f1196d815`

It is the same file as that branch's `cores/zxnext/src/rom/bootrom.bin`, so it
is the boot code of core 3.02.05 as well as 3.02.04.

## Copyright and licence

Written by members of the ZX Spectrum Next team. It includes a limited FAT
implementation from the Minimig project, (c) Dennis van Weeren, Jakub Bednarski
and AMR, adapted by the ZX Spectrum Next team.

The README inside `tbblue.zip` states:

> License applied to boot code versions 30204 and later is GPL3.

The licence text is in [`LICENSES/GPL-3.0.txt`](GPL-3.0.txt).

The boot code contains the "sinclair.fzx" font, which that README describes as
freeware, copyright Proxima Software, converted to FZX by Einar Saukas. The FZX
format is by Andrew Owen.

## Source

The ZX Spectrum Next team publishes this version as a binary. As of 2026-12-22
its source was not in the core repository or in the distribution repository
(<https://gitlab.com/thesmog358/tbblue>), whose `src/firmware/loader/` holds the
source of an earlier version. zx_go has no source beyond what is published
there. Ask the ZX Spectrum Next team for it.

## Relation to the rest of zx_go

The boot code is a separate program that zx_go loads as data; it is not linked
into zx_go. Only this file is under the GPL. The rest of zx_go is under its own
licence.

It is distinct from the NextZXOS ROMs (`enNextZX.rom`, `enNxtmmc.rom`), which
contain Amstrad / Sky copyrighted material and are not bundled. The user
downloads them from the official Spectrum Next distribution.

## Earlier releases

Up to v1.16.1 zx_go bundled `boot-30100.bin` as `tbblue_loader.rom` and
described it as GPLv3. The same README says boot code before 30204 contains the
Sinclair ROM font and is licensed only for use in non-commercial desktop
emulators, under the permission Amstrad gave emulator authors in 1999. It is no
longer bundled.
