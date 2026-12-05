# knocker-client

适用于自托管 Labean 的终端敲门客户端。在 Linux、macOS、Windows 上使用同一个程序完成配置、手动放行和后台服务管理。默认每 60 秒查询公网 IPv4，IP 变化或距上次成功放行满 4 小时时续期。

## 下载

在 GitHub Releases 选择与设备匹配的压缩包。对照同一版本的 `checksums.txt` 校验 SHA-256，然后解压。Windows 服务程序建议放在管理员可写的安装目录。服务启动使用安装时记录的二进制绝对路径。

| 系统 | 处理器 | 压缩包 |
| --- | --- | --- |
| Windows | Intel / AMD 64 位 | `knocker-client-windows-amd64.zip` |
| Windows | ARM64 | `knocker-client-windows-arm64.zip` |
| macOS | Intel | `knocker-client-darwin-amd64.zip` |
| macOS | Apple Silicon | `knocker-client-darwin-arm64.zip` |
| Linux | x86-64 | `knocker-client-linux-amd64.tar.gz` |
| Linux | ARM64 | `knocker-client-linux-arm64.tar.gz` |

## Windows 与 macOS

1. Windows 双击解压后的 `.exe`。macOS 双击解压后的 Unix 可执行文件，或在终端直接运行。
2. 确认用户名并填写密码。高级配置可修改端点、轮询间隔、强制续期间隔、IPv4 选项和退出行为。保存后自动查询公网 IP 验证连通性。
3. 选择安装后台服务，或从主菜单执行手动放行。Windows 注册、启停和卸载系统服务使用管理员权限。请用同一 Windows 账户完成初始配置和提权安装。使用其他管理员账户提权时，可在提权终端通过 `-c <绝对路径> install` 指定原配置。
4. macOS 使用当前用户的 `~/Library/LaunchAgents/KnockerClient.plist`，登录时自动启动，按当前用户安装即可。若 Finder 拦截已核验的发布文件，可尝试右键点击文件并选择“打开”。如果系统仍拦截，前往“系统设置 → 隐私与安全性”选择“仍要打开”，或仅对该文件执行 `xattr -d com.apple.quarantine ./knocker-client-darwin-arm64`。Intel Mac 将文件名替换成 amd64 版本。参见 [Apple 的打开说明](https://support.apple.com/zh-cn/102445)。

手动放行和注销均可在 TUI 中完成。修改配置后，如后台服务正在运行，请在 TUI 中重启服务使修改生效。

## Linux 部署

下载后解压。以 amd64 为例，将程序安装到系统目录，再通过 TUI 填写账号和密码并选择安装服务。ARM64 部署将两处 `amd64` 替换为 `arm64`。

```sh
tar -xzf knocker-client-linux-amd64.tar.gz
sudo install -m 0755 knocker-client-linux-amd64 /usr/local/bin/knocker-client
sudo /usr/local/bin/knocker-client -c /etc/knocker-client/config.json
```

如已安全准备好 `config.json`，可以用一条命令链完成复制和非交互安装。JSON 可按 [SPEC.md](SPEC.md) 中的默认模板填写。将用户名与密码留在配置文件，避免放进 shell 历史。

```sh
sudo install -m 0755 knocker-client-linux-amd64 /usr/local/bin/knocker-client &&
sudo install -d -m 0700 /etc/knocker-client &&
sudo install -m 0600 config.json /etc/knocker-client/config.json &&
sudo /usr/local/bin/knocker-client -c /etc/knocker-client/config.json install
```

systemd 日志可用 `sudo journalctl -u KnockerClient.service -f` 查看。macOS 使用 Console 按 `KnockerClient` 查看系统日志，Windows 使用事件查看器的“应用程序”日志。

## 命令与配置

```text
knocker-client [-c 配置文件] [run|knock|off|install|uninstall|start|stop|restart|status]
```

`-c` 放在子命令之前。守护进程启动时读取一次配置。无子命令进入 TUI。可用 `run` 在前台运行，按 Ctrl+C 退出。

| 系统 | 默认配置 |
| --- | --- |
| Linux | `$XDG_CONFIG_HOME/knocker-client/config.json`，通常为 `~/.config/knocker-client/config.json` |
| macOS | `~/Library/Application Support/knocker-client/config.json` |
| Windows | `%AppData%\knocker-client\config.json` |

密码以明文保存在本地配置中。Unix 文件以 `0600` 写入，Windows 配置目录需保持当前用户可访问的账户 ACL。配置中的 HTTPS 地址应指向你的 Labean 实例，IP 端点返回纯文本公网单播地址。服务通过系统信任库校验 TLS。关闭强制 IPv4 后可处理公网 IPv6。手动注销会影响共享当前公网 IP 的设备。守护进程正常退出时默认保留现有放行。

## 手机与网页端

Knocker PWA 随 Release 提供，可通过 Nginx 或 Caddy 托管，并添加到手机主屏幕。部署与安装步骤见 [PWA 使用说明](pwa/README.md)。

## 构建与发布

```sh
go test ./...
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" .
```

推送 `v*` 标签触发 GitHub Actions 发布，也可手动输入已有的版本标签触发。每个 Release 包含六种系统与架构的二进制、对应压缩包、两个 PWA 静态包和 SHA-256 清单。
