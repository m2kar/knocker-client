## 本版变更

- 首次启动需要填写自己的 HTTPS 服务地址、用户名和密码。已有配置可继续使用。
- 仓库源码采用 MIT 许可证。

## 下载

| 系统 | 架构 | 文件 |
| --- | --- | --- |
| macOS | Apple Silicon | `knocker-client-darwin-arm64.dmg` |
| macOS | Intel | `knocker-client-darwin-amd64.dmg` |
| Windows | x64 | `knocker-client-windows-amd64.msi` |
| Windows | ARM64 | `knocker-client-windows-arm64.msi` |
| Linux | x86-64 | `knocker-client-linux-amd64` |
| Linux | ARM64 | `knocker-client-linux-arm64` |
| Web / PWA | 通用 | `knocker-pwa-@TAG@.zip` |

`checksums.txt` 包含以上文件的 SHA-256 校验值。

- macOS 挂载 DMG 后，将 Knocker Client 拖入“应用程序”。本版使用 Ad-hoc 签名，首次打开时可尝试右键选择“打开”，或在核对校验值后执行 `xattr -dr com.apple.quarantine "/Applications/Knocker Client.app"`。首次打开时，系统可能询问是否允许操作 Terminal。
- Windows 双击 MSI 按向导安装，然后从开始菜单打开。MSI 和程序均未进行 Authenticode 签名，系统可能提示发布者未知。
- PWA 将 ZIP 解压到 HTTPS 站点根目录，参阅 [部署说明](https://github.com/m2kar/knocker-client/blob/@TAG@/pwa/README.md)。

## Linux 安装和卸载

使用直链安装或卸载。

```sh
curl -fsSL https://raw.githubusercontent.com/m2kar/knocker-client/@TAG@/scripts/install.sh | sudo sh -s -- --version @TAG@
curl -fsSL https://raw.githubusercontent.com/m2kar/knocker-client/@TAG@/scripts/install.sh | sudo sh -s -- --uninstall
```

离线安装时，将对应 Linux 二进制、`checksums.txt` 和 [install.sh](https://github.com/m2kar/knocker-client/blob/@TAG@/scripts/install.sh) 放到同一目录后执行。

```sh
sudo sh install.sh --asset-dir .
sudo sh install.sh --uninstall
```
