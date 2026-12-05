# Knocker PWA

Knocker 是 knocker-client 的零构建网页模块。解压 Release 中的 `knocker-pwa-<version>.tar.gz` 或 `.zip` 到 HTTPS 站点根目录即可使用。压缩包内是六个运行文件，解压后 `index.html` 应直接位于站点根目录。

```sh
sudo mkdir -p /var/www/knocker-pwa
sudo tar -xzf knocker-pwa-v0.2.0.tar.gz -C /var/www/knocker-pwa
```

## 接入接口

`/ip` 由网关返回连接的来源 IP。`/all/on` 和 `/all/off` 由网关认证并代理到 Labean。下例假定网关直接接收客户端连接，Labean 仅在本机监听 `127.0.0.1:8080`，并使用网关覆盖后的 `X-Real-IP`。如网关前还有 CDN 或负载均衡器，请按产品文档仅信任该代理的地址段，并让 `/ip` 和 Labean 使用同一个可信来源 IP。

### Nginx

先以交互方式用 `htpasswd -cB /etc/nginx/knocker.htpasswd <username>` 创建账号文件，并让 Nginx 进程可读。替换站点域名和证书路径。

```nginx
server {
    listen 443 ssl;
    server_name knock.example.com;
    ssl_certificate     /etc/ssl/knock.example.com/fullchain.pem;
    ssl_certificate_key /etc/ssl/knock.example.com/privkey.pem;

    root /var/www/knocker-pwa;
    index index.html;

    location = /ip {
        default_type text/plain;
        add_header Cache-Control "no-store" always;
        return 200 "$remote_addr\n";
    }

    location /all/ {
        auth_basic "Knocker";
        auth_basic_user_file /etc/nginx/knocker.htpasswd;
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_cache off;
        proxy_hide_header Cache-Control;
        add_header Cache-Control "no-store" always;
    }

    location ~ ^/(sw\.js|manifest\.json)$ {
        add_header Cache-Control "no-cache" always;
        try_files $uri =404;
    }

    location / {
        try_files $uri $uri/ =404;
    }
}
```

使用 `nginx -t` 校验配置后重载。静态文件必须以正确的 MIME 类型提供，通常由全局的 `include mime.types;` 配置处理。

### Caddy

以下配置使用 Caddy 2.8 或更新版本。运行 `caddy hash-password` 生成密码哈希，替换 `<username>` 和 `<bcrypt-hash>`。域名可解析且满足证书签发条件时，Caddy 可自动配置 HTTPS。

```caddyfile
knock.example.com {
    handle /ip {
        header Content-Type "text/plain; charset=utf-8"
        header Cache-Control "no-store"
        respond "{remote_host}" 200
    }

    handle /all/* {
        basic_auth {
            <username> <bcrypt-hash>
        }
        reverse_proxy 127.0.0.1:8080 {
            header_up X-Real-IP {remote_host}
            header_up X-Forwarded-For {remote_host}
            header_down Cache-Control "no-store"
        }
    }

    handle {
        root * /var/www/knocker-pwa
        @no_cache path /sw.js /manifest.json
        header @no_cache Cache-Control "no-cache"
        file_server
    }
}
```

使用 `caddy validate --config /etc/caddy/Caddyfile` 校验配置后重载。

## 添加到主屏幕

| 环境 | 操作 |
| --- | --- |
| iPhone Safari | 打开站点，点“共享 → 添加到主屏幕”。有“作为网页 App 打开”选项时将其开启。打开主屏幕上的图标后配置账号。 |
| Android Chrome | 打开站点，点菜单中的“添加到主屏幕”或“安装应用”，按提示完成。 |
| 桌面 Chrome / Edge | 从地址栏安装按钮或浏览器菜单中的安装入口添加。有些浏览器仅提供快捷方式，网页内的敲门功能亦可直接使用。 |

图标以 SVG 提供。对于要求 PNG 触控图标的旧版 iOS，可由部署者自行补充一个 PNG，并将 `apple-touch-icon` 指向该文件。

账号、密码和自动化偏好保存在当前浏览器的本地存储。请只在可信设备保留凭证。切换到安装后的独立窗口时，如浏览器分离存储，需在独立窗口重新配置。手动注销后，本次页面会话暂停自动放行，手动放行成功后恢复。前台保活依赖页面保持可见，无需让 Service Worker 或手机操作系统在后台持续运行。

## 验证部署

1. 打开站点并保存凭证，确认页面显示“已放行”、公网 IP 和放行时间。
2. 检查对 `/all/on` 和 `/all/off` 的无凭证请求返回 HTTP 401。若 Labean 本身配置了 Basic Auth，确保网关与后端使用一致的认证设置。
3. 断网后重开已访问过的页面，静态界面应可加载，敲门应显示网络错误。恢复网络后再次放行。
