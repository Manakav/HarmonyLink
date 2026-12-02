# HarmonyLink

[简体中文](README_zh_CN.md) · [Releases](https://github.com/Manakav/HarmonyLink/releases)

HarmonyLink is a HarmonyOS client based on [FlClash](https://github.com/chen08209/FlClash) and the [FlClash-ohos port](https://github.com/tljk/FlClash-ohos). This branch builds the ARM64 HarmonyOS app with package ID `com.manakav.harmonylink`.

- Use the **Tailscale** tab to sign in, name the device, see peers, and configure subnet routes or an exit node.
- HarmonyOS Rule mode can route Tailnet IP and MagicDNS traffic through Tailscale in the same VPN session as ordinary traffic. A Clash profile is optional.
- Import a Clash subscription via the app or `harmonylink://install-config?url=<URL-encoded subscription URL>`.

## Releases

The first preview is an unsigned ARM64 HAP for developers. Use DevEco Studio to sign it for your test device before installing. The release includes a checksum and the corresponding source archive. App launch, VPN start and stop, login, device renaming, and Tailnet IP and MagicDNS access were verified on MatePad Edge with HarmonyOS API 26.

## Build

Use the Flutter OHOS 3.47.7 preview toolchain, DevEco HarmonyOS SDK 26.0.0.821 and JDK 21, the [OpenHarmony Go port](https://github.com/DreamistW/go-ohos-port) at Go 1.27.3, and Rust 1.98.1 with the `aarch64-unknown-linux-ohos` target. Set `DEVECO_SDK_HOME` to the installed SDK and put Flutter, Go, and Rust on `PATH`.

```sh
git clone --branch harmonyos --recurse-submodules https://github.com/Manakav/HarmonyLink.git
cd HarmonyLink
flutter pub get
dart setup.dart ohos --arch arm64 --targets hap --env stable
```

The packager writes the unsigned HAP under `dist/`. Keep signing profiles, private keys, and device credentials outside the source tree.

## Source and license

The HarmonyOS port baseline is [FlClash-ohos at `07356ea5`](https://github.com/tljk/FlClash-ohos/commit/07356ea5fcb827cf807935f0b1c246563b4f89a5). The repository pins the [Mihomo fork](https://github.com/tljk/Clash.Meta/tree/70527a30343262cb7ffcf776ae8f99cd58b6f9db) in `core/Clash.Meta`. HarmonyLink adds its own package identity, branding, and Tailscale integration on this branch.

HarmonyLink is distributed under the [GNU GPL v3](LICENSE). See the source archive and the pinned dependencies for their notices and licenses.
