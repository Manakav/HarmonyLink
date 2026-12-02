# HarmonyLink

[English](README.md) · [版本发布](https://github.com/Manakav/HarmonyLink/releases)

HarmonyLink 是基于 [FlClash](https://github.com/chen08209/FlClash) 和 [FlClash-ohos 移植版](https://github.com/tljk/FlClash-ohos) 的鸿蒙客户端。本分支构建 ARM64 鸿蒙应用，包名为 `com.manakav.harmonylink`。

- 从 **Tailscale** 一级页面登录、设置设备名、查看设备，并配置子网路由和出口节点。
- 在规则模式下，同一个鸿蒙 VPN 会话可同时访问 Tailnet IP、MagicDNS 和普通网站。仅使用 Tailscale 时可以直接启动 VPN。
- 应用支持导入 Clash 订阅。也可使用 `harmonylink://install-config?url=<编码后的订阅链接>` 导入。

## 获取预览版

首版发布提供开发用的未签名 ARM64 HAP。请在 DevEco Studio 中使用自己的调试签名为测试设备签名后安装。发布页同时提供校验值和对应源码。MatePad Edge（HarmonyOS API 26）已验证应用启动、VPN 启停、登录、设备改名及 Tailnet IP 和 MagicDNS 访问。

## 从源码构建

构建使用 Flutter OHOS 3.47.7 预览版、DevEco HarmonyOS SDK 26.0.0.821、JDK 21、[OpenHarmony Go 工具链](https://github.com/DreamistW/go-ohos-port) Go 1.27.3 和 Rust 1.98.1。Rust 需安装 `aarch64-unknown-linux-ohos` target。将 `DEVECO_SDK_HOME` 指向已安装的 SDK，并将 Flutter、Go 和 Rust 加入 `PATH`。

```sh
git clone --branch harmonyos --recurse-submodules https://github.com/Manakav/HarmonyLink.git
cd HarmonyLink
flutter pub get
dart setup.dart ohos --arch arm64 --targets hap --env stable
```

未签名 HAP 输出至 `dist/`。签名配置、私钥及设备凭据应存放在源码树之外。

## 来源与许可证

鸿蒙适配以 [FlClash-ohos 的 `07356ea5`](https://github.com/tljk/FlClash-ohos/commit/07356ea5fcb827cf807935f0b1c246563b4f89a5) 为基线。`core/Clash.Meta` 子模块锁定到 [Mihomo 适配提交](https://github.com/tljk/Clash.Meta/tree/70527a30343262cb7ffcf776ae8f99cd58b6f9db)。HarmonyLink 在本分支加入独立的应用标识、品牌及 Tailscale 功能。

HarmonyLink 按 [GNU GPL v3](LICENSE) 发布。第三方许可及版权声明随源码和锁定的依赖保留。
