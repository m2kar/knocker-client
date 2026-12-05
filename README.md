# knocker-client

Knocker Client 为自托管 Labean 自动更新公网 IP 白名单。Go 客户端支持手动放行、注销和后台保活，静态 PWA 适合从手机主屏幕打开。后台默认每 60 秒查询公网 IPv4，在 IP 变化或距上次成功放行满 4 小时时续期。

## 下载与安装

在 [GitHub Releases](https://github.com/m2kar/knocker-client/releases) 下载对应架构的文件，并用同一发行版的 `checksums.txt` 核对 SHA-256。

| 系统 | 架构 | 文件 |
| --- | --- | --- |
| macOS | Apple Silicon | `knocker-client-darwin-arm64.dmg` |
| macOS | Intel | `knocker-client-darwin-amd64.dmg` |
| Windows | x64 | `knocker-client-windows-amd64.msi` |
| Windows | ARM64 | `knocker-client-windows-arm64.msi` |
| Linux | x86-64 | `knocker-client-linux-amd64` |
| Linux | ARM64 | `knocker-client-linux-arm64` |
| Web / PWA | 通用 | `knocker-pwa-<tag>.zip` |

### macOS

挂载 DMG，将 Knocker Client 拖到“应用程序”，再从“应用程序”打开。启动器会打开 Terminal 显示配置菜单。首次启动时，若系统请求允许 Knocker Client 操作 Terminal，请允许。

发行版使用 Ad-hoc 签名。核对校验值后，若系统拦截应用，可尝试右键选择“打开”，或在“系统设置 → 隐私与安全性”选择“仍要打开”。也可仅移除这个应用的隔离属性。

```sh
xattr -dr com.apple.quarantine "/Applications/Knocker Client.app"
```

当前用户可直接注册 LaunchAgent，服务在登录后运行。日志可在 Console 中按 `KnockerClient` 查找。

### Windows

双击 MSI，按向导安装，然后从开始菜单打开 Knocker Client。可在向导中添加桌面快捷方式。新开的 PowerShell 或 CMD 可以直接执行 `knocker-client`。本版 MSI 和程序均未做 Authenticode 签名，Windows 可能显示发布者未知。

从日常使用的账户启动安装程序。安装器给该账户、Administrators 和 LocalSystem 分配共享配置访问权。日常编辑使用普通窗口，注册或控制服务时以管理员身份重新打开。旧版用户配置会在首次启动时提示保存到共享位置。若有此前从其他路径注册的服务，先用管理员终端卸载该服务，再从 MSI 安装目录中的程序重新注册。覆盖安装保留共享配置，之后可从 TUI 注册后台服务。

### Linux

可通过直链安装或升级到最新版本。脚本自动选择架构、核对 SHA-256，并在更新正在运行的服务时暂停服务、原子替换程序、恢复服务。如新版启动失败且有旧版程序，脚本会尝试回滚。

```sh
curl -fsSL https://raw.githubusercontent.com/m2kar/knocker-client/master/scripts/install.sh | sudo sh
```

指定版本或卸载。

```sh
curl -fsSL https://raw.githubusercontent.com/m2kar/knocker-client/master/scripts/install.sh | sudo sh -s -- --version v0.4.0
curl -fsSL https://raw.githubusercontent.com/m2kar/knocker-client/master/scripts/install.sh | sudo sh -s -- --uninstall
```

离线安装时，将对应 Linux 二进制、`checksums.txt` 和 [install.sh](scripts/install.sh) 放在同一目录，再运行以下命令。脚本同样会执行 SHA-256 校验。

```sh
sudo sh install.sh --asset-dir .
sudo sh install.sh --uninstall
```

初次安装运行 `sudo knocker-client`，填写自己的 HTTPS 服务地址、用户名和密码，再选择是否安装后台服务。Linux 系统级配置默认位于 `/etc/knocker-client/config.json`，卸载会保留配置和状态。systemd 日志可用 `sudo journalctl -u KnockerClient.service -f` 查看。

## 命令与配置

首次启动时，填写自托管服务的 HTTPS 地址、用户名和密码。服务地址可以包含部署前缀，例如 `https://knock.example.com/gateway`，客户端会在地址后追加 `/ip`、`/all/on` 和 `/all/off`。可在高级设置中分别指定各端点。已有配置会直接读取，也可通过 `-c` 使用自行准备的配置。

```text
knocker-client [-c 配置文件] [run|knock|off|install|uninstall|start|stop|restart|status|version]
```

无子命令进入 TUI。`-c` 可放在子命令之前或之后。`--version` 和 `-v` 都可显示客户端版本。`status` 显示服务状态、最近检测和最近放行记录，以及最新异常。TUI 可手动刷新公网 IP，修改配置后可立即重启服务。

| 运行环境 | 默认配置 |
| --- | --- |
| Linux root | `/etc/knocker-client/config.json` |
| Linux 普通用户 | `$XDG_CONFIG_HOME/knocker-client/config.json`，通常为 `~/.config/knocker-client/config.json` |
| macOS | `~/Library/Application Support/knocker-client/config.json` |
| Windows | `%ProgramData%\knocker-client\config.json` |

旧版 Linux 系统服务如通过 `-c` 注册了其他路径，应继续用相同路径管理配置，或保存到新默认目录并重新注册服务。密码以明文保存在受文件权限保护的本地配置中。后台服务在配置文件旁保存不含凭证的 `state.json`。守护进程正常退出时默认保留放行。手动注销会影响共享当前公网 IP 的设备。

手机或网页端的部署步骤见 [PWA 使用说明](pwa/README.md)。

## 构建与发布

Go 1.23 或更新版本可编译客户端。无版本注入时显示 `dev`。

```sh
go test -race ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" .
```

推送 `vMAJOR.MINOR.PATCH` 标签触发多平台构建与发布。GitHub Actions 也可通过现有标签执行试跑，将“Publish to GitHub Releases”留为关闭即可审阅试跑产物。对旧版本使用其标签上的历史工作流。原生安装包在 macOS 和 Windows runner 上生成。

## 许可

本项目使用 [MIT 许可证](LICENSE)。
