# knocker-client 技术设计规格书

## 1. 项目定位

为自托管 [Labean Web 敲门服务](https://knock.m2kar.cn) 提供 Linux、Windows、macOS 客户端。应用用纯 Go 构建，`CGO_ENABLED=0`。同一个二进制既可显示交互式 TUI，也可由系统服务管理器启动守护进程。

无子命令时进入 TUI。Windows 从资源管理器双击，macOS 从 Finder 打开，Linux 在终端或 SSH 会话运行。有子命令时适用于自动化部署。运行状态实时计算，持久配置以单个 JSON 文件保存。

```mermaid
flowchart TD
    App["knocker-client"] -->|无子命令| TUI["TUI"]
    App -->|run| Daemon["守护进程"]
    TUI --> Config["config.json"]
    Daemon --> Config
    TUI --> Labean["Labean HTTPS 接口"]
    Daemon --> Labean
    TUI --> Service["系统服务管理器"]
    Service --> Daemon
```

## 2. 源码和构建

Go 模块名为 `knocker-client`，支持 Go 1.23 及更新版本。直接依赖为 `github.com/charmbracelet/huh` 和 `github.com/kardianos/service`。

| 文件 | 职责 |
| --- | --- |
| `main.go` | 入口、全局参数和子命令路由 |
| `config.go` | 配置目录、读写和校验 |
| `knock.go` | HTTP、地址校验、定期检测和续期 |
| `service.go` | 系统服务生命周期及日志 |
| `tui.go` | 初始化、配置编辑、状态和操作菜单 |
| `console_windows.go` | Windows 原生控制台检测 |
| `config_test.go`、`knock_test.go` | 配置与敲门逻辑单元测试 |
| `.github/workflows/release.yml` | 交叉编译、校验和与 GitHub Release 发布 |
| `README.md` | 下载、配置、使用和部署 |

## 3. 配置

默认调用 `os.UserConfigDir()` 并追加 `knocker-client/config.json`。显式指定的 `-c <path>` 转成绝对路径。服务工作目录与配置路径无关。

| 平台 | 默认配置路径 |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/knocker-client/config.json`，通常为 `~/.config/knocker-client/config.json` |
| macOS | `~/Library/Application Support/knocker-client/config.json` |
| Windows | `%AppData%\knocker-client\config.json` |

配置以 `0600` 保存。Windows 文件的实际访问权限由 NTFS ACL 决定。首次运行采用以下默认值。

```json
{
  "ip_url": "https://knock.m2kar.cn/ip",
  "on_url": "https://knock.m2kar.cn/all/on",
  "off_url": "https://knock.m2kar.cn/all/off",
  "username": "rui",
  "password": "",
  "check_interval_sec": 60,
  "force_renew_sec": 14400,
  "force_ipv4": true,
  "off_on_exit": false
}
```

## 4. 网络与守护循环

- 三个端点均使用 HTTPS GET、Basic Auth 及 `User-Agent: knocker-client/1.0`。请求总超时 10 秒，TLS 握手超时 8 秒。关闭连接复用，开启 `force_ipv4` 时强制使用 `tcp4` 拨号。
- 启动后立即查询 `ip_url`，预期响应体是一个公网单播 IP 地址。校验成功后请求 `on_url`。
- 按 `check_interval_sec` 查询 IP。IP 变化、首次注册未成功，或距离上次成功放行满 `force_renew_sec` 时请求 `on_url`。仅在收到 HTTP 2xx 时更新上次成功的 IP 和时间。失败时记录 Warning 并在下一轮继续。
- 默认停止守护进程时保留放行配置。启用 `off_on_exit` 时，正常退出流程会请求一次 `off_url`。
- 手动 `knock` 先查询地址再放行。手动 `off` 直接请求注销接口。

## 5. 系统服务及操作

服务名为 `KnockerClient`，显示名为 `M2Kar Knocker Client`，描述为 `Automatically updates public IP whitelist on IP change.`。服务启动参数是 `-c <绝对配置路径> run`。

Linux 使用系统级服务，Windows 使用 Windows Service，macOS 使用当前用户的 LaunchAgent（`UserService: true`，登录后启动）。安装并立即启动，卸载前停止。服务支持独立启停、重启与状态查询，日志交由操作系统接收。

| 子命令 | 操作 |
| --- | --- |
| `run` | 运行守护循环 |
| `knock` | 查询 IP 并放行 |
| `off` | 注销放行 |
| `install` | 安装并启动 |
| `uninstall` | 停止并卸载 |
| `start`、`stop`、`restart` | 控制服务 |
| `status` | 查询服务状态 |

配置缺失或密码为空时，TUI 引导填写掩码密码和可选高级配置。保存后自动测试 IP 端点，并在服务尚未安装时询问是否安装。主界面实时显示配置路径、公网 IP 和服务状态，提供放行、注销、配置编辑、退出和对应于当前服务状态的管理选项。

Windows 注册服务权限不足时提示右键以管理员身份运行；独立控制台启动 TUI 时，致命错误显示后等待回车。macOS 首次打开未公证下载文件的步骤见 README。

## 6. 发布与验收

推送 `v*` 标签或传入已有标签手动触发发布。单个 Ubuntu Runner 在 `CGO_ENABLED=0` 下交叉编译 Linux、macOS、Windows 的 amd64 和 arm64，共六种组合。使用 `go build -trimpath -ldflags="-s -w"`。Linux 额外提供 `.tar.gz`，macOS 和 Windows 提供 `.zip`，macOS ZIP 保留可执行权限。发布包含所有二进制和压缩包的 SHA-256 清单。

本地验收至少执行 `go test ./...`，覆盖配置读写、IP 校验、IP 变更触发、四小时续期和失败重试，并验证六种目标组合均可交叉编译。
