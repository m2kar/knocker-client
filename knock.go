package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const (
	userAgent = "knocker-client/1.0"
	maxIPBody = 256
)

type knockClient struct {
	config config
	http   *http.Client
}

func newKnockClient(cfg config) *knockClient {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	transport := &http.Transport{
		DisableKeepAlives:   true,
		TLSHandshakeTimeout: 8 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if cfg.ForceIPv4 {
				network = "tcp4"
			}
			return dialer.DialContext(ctx, network, address)
		},
	}
	return &knockClient{cfg, &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
		// Treat redirects as non-2xx responses and keep credentials on the configured endpoint.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *knockClient) get(ctx context.Context, operation, endpoint string, readBody bool) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: 无法创建请求", operation)
	}
	req.SetBasicAuth(c.config.Username, c.config.Password)
	req.Header.Set("User-Agent", userAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		// Do returns a *url.Error containing the full URL. Keep URL query data out of logs.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var networkErr net.Error
		if errors.As(err, &networkErr) && networkErr.Timeout() {
			return nil, fmt.Errorf("%s: 请求超时", operation)
		}
		return nil, fmt.Errorf("%s: HTTPS 请求失败，请检查网络及服务端 TLS 配置", operation)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s: HTTP %d", operation, resp.StatusCode)
	}
	if !readBody {
		return nil, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIPBody+1))
	if err != nil {
		return nil, fmt.Errorf("%s: 读取响应: %w", operation, err)
	}
	if len(body) > maxIPBody {
		return nil, fmt.Errorf("%s: 响应过长", operation)
	}
	return body, nil
}

var nonPublicIPRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:2::/48"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("3fff::/20"),
}

var globalIPv6Range = netip.MustParsePrefix("2000::/3")

func parsePublicIP(body []byte, ipv4Only bool) (netip.Addr, error) {
	ip, err := netip.ParseAddr(strings.TrimSpace(string(body)))
	if err != nil || ip.Zone() != "" {
		return netip.Addr{}, errors.New("IP 查询响应必须是一个有效的 IP 地址")
	}
	ip = ip.Unmap()
	if ipv4Only && !ip.Is4() {
		return netip.Addr{}, errors.New("服务端返回 IPv6 地址，但客户端设置为仅使用 IPv4")
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !globalIPv6Range.Contains(ip)) {
		return netip.Addr{}, errors.New("服务端返回的地址不属于公网单播 IP")
	}
	for _, reserved := range nonPublicIPRanges {
		if reserved.Contains(ip) {
			return netip.Addr{}, errors.New("服务端返回的地址属于特殊用途 IP 地址段")
		}
	}
	return ip, nil
}

func (c *knockClient) publicIP(ctx context.Context) (netip.Addr, error) {
	body, err := c.get(ctx, "查询公网 IP", c.config.IPURL, true)
	if err != nil {
		return netip.Addr{}, err
	}
	return parsePublicIP(body, c.config.ForceIPv4)
}

func (c *knockClient) on(ctx context.Context) error {
	_, err := c.get(ctx, "放行", c.config.OnURL, false)
	return err
}

func (c *knockClient) off(ctx context.Context) error {
	_, err := c.get(ctx, "注销放行", c.config.OffURL, false)
	return err
}

func (c *knockClient) knock(ctx context.Context) (netip.Addr, error) {
	ip, err := c.publicIP(ctx)
	if err != nil {
		return netip.Addr{}, err
	}
	return ip, c.on(ctx)
}

type daemonState struct {
	lastIP        netip.Addr
	lastKnockTime time.Time
}

func (c *knockClient) checkAndRenew(ctx context.Context, state *daemonState, now func() time.Time) (bool, error) {
	ip, err := c.publicIP(ctx)
	if err != nil {
		return false, err
	}
	renewal := time.Duration(c.config.ForceRenewSec) * time.Second
	if ip == state.lastIP && now().Sub(state.lastKnockTime) < renewal {
		return false, nil
	}
	if err := c.on(ctx); err != nil {
		return false, err
	}
	state.lastIP, state.lastKnockTime = ip, now()
	return true, nil
}

type daemonLogger interface {
	Info(...interface{}) error
	Warning(...interface{}) error
}

func (c *knockClient) runDaemon(ctx context.Context, logger daemonLogger) {
	ticker := time.NewTicker(time.Duration(c.config.CheckIntervalSec) * time.Second)
	defer ticker.Stop()
	var state daemonState
	for ctx.Err() == nil {
		renewed, err := c.checkAndRenew(ctx, &state, time.Now)
		switch {
		case err != nil && ctx.Err() == nil:
			_ = logger.Warning(err.Error())
		case renewed:
			_ = logger.Info("已放行公网 IP ", state.lastIP.String())
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	// Use an independent deadline because the daemon context has been cancelled.
	if c.config.OffOnExit {
		offCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := c.off(offCtx); err != nil {
			_ = logger.Warning("退出时注销放行失败: ", err.Error())
		}
	}
}
