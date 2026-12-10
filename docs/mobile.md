# Android and iOS

zx_go builds for Android and iOS from the same source as the desktop app. The
mobile build runs the same emulator core and replaces the desktop window with
a touch front end:

- the emulator screen, scaled to fit with square pixels;
- an on-screen 40-key Spectrum keyboard, with CAPS SHIFT and SYMBOL SHIFT that
  latch on a tap, so one finger can type shifted keys (two-finger chords work
  too);
- a touch joystick (3x3 pad with diagonals, plus FIRE) as Kempston, Cursor,
  Sinclair 1 or Sinclair 2;
- a machine picker: 48K, 128K, +2, +2A, +3, Pentagon 128, ZX81, ZX80;
- Load, through the platform file picker: `.tap`, `.tzx`, `.z80`, `.sna`,
  `.szx`, `.p`/`.81` and `.o`/`.80`. A file that needs another machine
  switches to it first: a ZX81 program to the ZX81, a 128K snapshot on a 48K or
  +2A/+3 to a 128K, a Spectrum file on a ZX80/ZX81 to a 48K;
- Pause/Resume and Reset. The emulator also pauses while the app is in the
  background.

Sound plays through the device. Only the ROMs embedded in the app are used.

## Prerequisites

| | Android | iOS |
|---|---|---|
| Go | the version in `go.mod` or newer | same |
| fyne CLI | `go install fyne.io/tools/cmd/fyne@latest` (v1.7.5 tested) | same |
| Platform tools | Android NDK. On macOS: `brew install --cask android-ndk`, which installs to `/opt/homebrew/share/android-ndk` | Xcode with the iOS SDK and simulator runtime |
| Signing | none for a debug APK (the fyne CLI signs it with a debug key) | none for the simulator; a device build needs an Apple Development certificate and a provisioning profile |

The Android SDK itself is not needed to build the debug APK. It is needed to
run the Android emulator or `adb` (see "Running" below).

## Building

```sh
make mobile-android    # bin/mobile/zx_go.apk (arm64-v8a)
make mobile-ios-sim    # bin/mobile/zx-go-simulator.app
make mobile-ios IOS_CERT="Apple Development: Name (ID)" IOS_PROFILE="profile name"
                       # bin/mobile/zx-go.app, signed for a device
make mobile-preview    # the touch front end in a desktop window
```

`ANDROID_NDK_HOME` defaults to the Homebrew location and can be overridden on
the `make` line. The version comes from `pkg/version`; set `MOBILE_BUILD` to
raise the build number for a store upload.

`make mobile-preview` runs the same touch UI on the desktop through Fyne's
mobile driver (build tag `mobile`); the mouse acts as a single finger. It is
the quickest way to check a UI change.

### Signed iOS device build

`IOS_PROFILE` must name a manually managed provisioning profile that covers the
bundle ID `com.conorarmstrong.zxgo` and includes the certificate in
`IOS_CERT`. Xcode-managed team profiles are refused by the manual signing the
fyne CLI sets up. To let Xcode sign automatically instead (it registers the
bundle ID with your Apple developer account), run:

```sh
cd cmd/zx_go
fyne package --os ios --app-id com.conorarmstrong.zxgo --name zx_go --icon Icon.png --profile ""
```

An empty `--profile` selects automatic signing with the first Apple
Development certificate in the keychain. Neither signed path has been run yet.
Install the resulting `.app` from Xcode's Devices and Simulators window.

## Running

- iOS simulator: `xcrun simctl install booted bin/mobile/zx-go-simulator.app`,
  then `xcrun simctl launch booted com.conorarmstrong.zxgo`.
- Android device or emulator: `adb install bin/mobile/zx_go.apk`. `adb` and the
  emulator come with the Android SDK (`sdkmanager "platform-tools" "emulator"`
  plus a system image), which requires accepting the SDK licence.

## Limitations

- **The Spectrum Next and the SAM Coupé are desktop-only.** The Next needs the
  user's licensed ROMs and an SD card image; the SAM has its own keyboard
  matrix, which the on-screen keyboard does not drive.
- **Disk images, cartridges, RZX, save states and the debuggers are not in the
  mobile UI.** The desktop CLI flags and `config.json` are not read.
- **The iOS simulator shows a black screen** on the simulator runtimes tested
  (iOS 26.5 and 27.2 on Apple silicon). A minimal Fyne app with nothing but a
  label does the same, so this is the simulator's OpenGL ES path, not zx_go.
  The app runs there (the emulation goroutine uses about 15% of one host core).
- **Android builds are arm64 only** (`android/arm64`). `fyne package --os
  android` builds all four ABIs if a 32-bit or x86 build is wanted.
- The APK is about 47 MB: a debug build with symbols and every embedded ROM.
