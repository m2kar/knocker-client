# knocker-client 技术规格

## 1. 运行方式

同一个 Go 程序提供终端 TUI、CLI 和后台服务。无子命令进入 TUI。支持 `knock`、`off`、`install`、`uninstall`、`start`、`stop`、`restart`、`run`、`status`、`version`。配置参数 `-c` 可在子命令前后使用。

`version` 缺省为 `dev`，发布构建以 `-X main.version=<tag>` 注入。TUI、`version`、`-v`、`--version` 和 HTTP User-Agent 采用同一版本号。PWA 的接口与静态部署规格见 [pwa/SPEC.md](pwa/SPEC.md)。

## 2. 配置与守护状态

Linux root 默认读 `/etc/knocker-client/config.json`。Linux 普通用户及 macOS 使用用户配置目录，Windows 默认使用 `%ProgramData%\knocker-client\config.json`。显式路径转成绝对路径并写入系统服务启动参数。Windows 首次启动可载入当前账户旧配置，引导保存到共享目录。Unix 配置和状态文件以 `0600` 写入，Windows 由 MSI 设置目录 ACL。配置和状态使用同目录临时文件完整写入后替换。

默认参数如下。

```json
{
  "ip_url": "https://knock.m2kar.cn/ip",
  "on_url": "https://knock.m2kar.cn/all/on",
  "off_url": "https://knock.m2kar.cn/all/off",
  "username": "",
  "password": "",
  "check_interval_sec": 60,
  "force_renew_sec": 14400,
  "force_ipv4": true,
  "off_on_exit": false
}
```

每次检测结束后写入 `last_ip`、`last_success_at`、`last_check_at` 和 `last_error`。默认文件名为同目录 `state.json`，自定义配置文件名使用 `<配置文件>.state.json`。成功放行更新 IP 与时间，检测异常保留上次成功信息。CLI 和 TUI 显示最近检测及错误。菜单重绘仅读取本地状态，手动刷新 IP 超时为 3 秒，手动放行复用已查询的 IP。保存运行中服务的配置后，TUI 确认是否重启。

## 3. 网络与服务

客户端通过 HTTPS GET 访问三个端点，使用 Basic Auth，禁用连接复用，默认强制 IPv4。请求上限 10 秒，TLS 握手上限 8 秒。错误提示区分认证、拒绝访问、DNS、连接拒绝和 TLS 证书问题。日志与状态不输出完整 URL 或密码。

服务启动立即查询并放行。后续在 IP 变化或满 4 小时时更新白名单。成功响应为 HTTP 2xx。失败后可在 5 秒、15 秒、30 秒各重试一次，再回到常规检查间隔，重试间隔不超过配置的检查间隔。可选退出时注销。

服务名为 `KnockerClient`。macOS 使用当前用户的 LaunchAgent，启动路径为 Bundle 内的核心程序。Windows 使用系统服务，各管理动作共用 UAC 权限提示。Linux 使用系统服务，安装器保留配置，并在运行中的服务升级失败时尝试恢复旧版。

## 4. 发行产物

| 系统 | 架构 | 格式 |
| --- | --- | --- |
| macOS | amd64、arm64 | 每种架构一个 DMG |
| Windows | amd64、arm64 | 每种架构一个 MSI |
| Linux | amd64、arm64 | 每种架构一个裸静态 ELF |
| Web | 通用 | 一个 PWA ZIP，仅含六个静态文件 |

图标以 `pwa/icon.svg` 为源文件。macOS 派生圆角留白图标和 ICNS，打包进含 Terminal 启动器的 Bundle。DMG 含应用及 Applications 链接，当前采用 Ad-hoc 签名。Windows 生成多尺寸 ICO、按架构嵌入 PE 资源。WiX MSI 安装到 Program Files，提供开始菜单、可选桌面快捷方式、系统 PATH、共享目录 ACL、覆盖升级和卸载服务清理。当前 Windows 产物未签名。

发布流水线先运行 Go 竞态测试，再由 Ubuntu、macOS、Windows 并行构建。汇总步骤检查核心六个产物和一个 PWA ZIP，对最终产物生成并校验 `checksums.txt`，随下载对照表发布。手动运行可生成试跑资产。
