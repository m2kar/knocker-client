package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/kardianos/service"
)

func runTUI(path string, cfg config, migrateLegacy bool) error {
	ctx := context.Background()
	manager, managerErr := newService(path, &daemonProgram{})
	message := ""
	ipText := "可选择刷新公网 IP"
	if cfg.validateReady() != nil || migrateLegacy {
		if migrateLegacy {
			fmt.Println("检测到旧版用户配置。保存后将迁移到共享目录：", path)
		} else {
			fmt.Println("初始化 Knocker Client")
		}
		if err := editConfig(path, &cfg); err != nil {
			return err
		}
		fmt.Println("正在测试服务端连通性…")
		ip, err := refreshIP(ctx, newKnockClient(cfg))
		if err == nil {
			ipText = ip.String()
			fmt.Println("连通性测试通过，公网 IP", ip)
		} else {
			fmt.Println("连通性测试失败：", err)
		}

		if managerErr == nil {
			_, err := serviceStatus(manager)
			if errors.Is(err, service.ErrNotInstalled) {
				var install bool
				err := huh.NewConfirm().Title("是否立即安装为开机自启后台服务？").
					Affirmative("安装").Negative("稍后").Value(&install).Run()
				if err != nil && !errors.Is(err, huh.ErrUserAborted) {
					return err
				}
				if err == nil && install {
					message = performServiceAction(manager, "install")
				}
			}
		}
	}

	for {
		client := newKnockClient(cfg)
		status, statusErr := service.StatusUnknown, managerErr
		if managerErr == nil {
			status, statusErr = serviceStatus(manager)
		}
		options := []huh.Option[string]{
			huh.NewOption("立即放行当前 IP", "knock"),
			huh.NewOption("注销当前 IP 放行", "off"),
			huh.NewOption("刷新公网 IP 和后台状态", "refresh"),
		}
		switch {
		case errors.Is(statusErr, service.ErrNotInstalled):
			options = append(options, huh.NewOption("安装并启动后台自启服务", "install"))
		case statusErr == nil && status == service.StatusRunning:
			options = append(options, huh.NewOption("重启后台服务", "restart"),
				huh.NewOption("停止后台服务", "stop"),
				huh.NewOption("停止并卸载后台服务", "uninstall"))
		case statusErr == nil && status == service.StatusStopped:
			options = append(options, huh.NewOption("启动后台自启服务", "start"),
				huh.NewOption("卸载后台服务", "uninstall"))
		}
		options = append(options, huh.NewOption("修改服务地址、账号和配置", "edit"),
			huh.NewOption("退出", "quit"))

		description := fmt.Sprintf("配置文件  %s\n公网 IP   %s\n后台服务  %s\n%s",
			path, ipText, serviceStatusText(status, statusErr), snapshotText(path))
		if message != "" {
			description += "\n\n" + message
		}
		var action string
		err := huh.NewSelect[string]().Title("Knocker Client " + version).Description(description).
			Options(options...).Value(&action).Run()
		if err != nil {
			return err
		}

		message = ""
		switch action {
		case "quit":
			return nil
		case "knock", "off":
			var ip netip.Addr
			ip, message, err = manualAction(ctx, client, action)
			if ip.IsValid() {
				ipText = ip.String()
			}
			if err != nil {
				message = err.Error()
			}
		case "refresh":
			fmt.Println("正在刷新公网 IP…")
			ip, err := refreshIP(ctx, client)
			if err != nil {
				message = err.Error()
			} else {
				ipText = ip.String()
			}
		case "edit":
			err := editConfig(path, &cfg)
			switch {
			case errors.Is(err, huh.ErrUserAborted):
			case err != nil:
				message = err.Error()
			default:
				message = "配置已保存"
				ipText = "可选择刷新公网 IP"
				if statusErr == nil && status == service.StatusRunning {
					var restart bool
					err := huh.NewConfirm().Title("是否立即重启后台服务使新配置生效？").
						Affirmative("重启").Negative("稍后").Value(&restart).Run()
					if err != nil && !errors.Is(err, huh.ErrUserAborted) {
						return err
					}
					if err == nil && restart {
						message += "。" + performServiceAction(manager, "restart")
					} else {
						message += "。重启后台服务后生效"
					}
				}
			}
		default:
			message = performServiceAction(manager, action)
		}
	}
}

func refreshIP(ctx context.Context, client *knockClient) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return client.publicIP(ctx)
}

func performServiceAction(s service.Service, action string) string {
	if err := serviceAction(s, action); err != nil {
		return err.Error()
	}
	switch action {
	case "uninstall":
		return "后台服务已卸载"
	case "restart":
		return "后台服务已重启"
	case "stop":
		return "后台服务已停止"
	default:
		return "后台服务已启动"
	}
}

func editConfig(path string, current *config) error {
	cfg := *current
	base := cfg.serverURL()
	serverField := huh.NewInput().Title("HTTPS 服务地址").Placeholder("https://knock.example.com").Value(&base)
	if cfg.hasEndpoints() && base == "" {
		serverField.Description("已配置独立的接口地址。留空保留，或填写新地址统一替换。")
	}
	serverField.Validate(func(value string) error {
		if strings.TrimSpace(value) == "" && cfg.hasEndpoints() {
			return nil
		}
		candidate := cfg
		return candidate.setServerURL(value)
	})
	var password string
	passwordField := huh.NewInput().Title("密码").EchoMode(huh.EchoModePassword).Value(&password)
	if cfg.Password == "" {
		passwordField.Validate(func(value string) error {
			if value == "" {
				return errors.New("请输入密码")
			}
			return nil
		})
	} else {
		passwordField.Placeholder("留空保留现有密码")
	}
	var advanced bool
	account := huh.NewGroup(
		serverField,
		huh.NewInput().Title("用户名").Value(&cfg.Username).Validate(validateUsername),
		passwordField,
		huh.NewConfirm().Title("修改高级配置？").Affirmative("修改").Negative("跳过").Value(&advanced),
	)
	if err := huh.NewForm(account).Run(); err != nil {
		return err
	}
	if strings.TrimSpace(base) != "" {
		if err := cfg.setServerURL(base); err != nil {
			return err
		}
	}
	if password != "" {
		cfg.Password = password
	}
	if advanced {
		var err error
		cfg, err = editAdvancedConfig(cfg)
		if err != nil {
			return err
		}
	}

	if err := cfg.validateReady(); err != nil {
		return err
	}
	if err := saveConfig(path, cfg); err != nil {
		return fmt.Errorf("保存配置: %w", err)
	}
	*current = cfg
	return nil
}

func editAdvancedConfig(cfg config) (config, error) {
	check := strconv.FormatInt(cfg.CheckIntervalSec, 10)
	renew := strconv.FormatInt(cfg.ForceRenewSec, 10)
	validateSeconds := func(value string) error {
		seconds, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return errors.New("请输入正整数秒数")
		}
		return validateInterval(seconds)
	}
	if err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("公网 IP 查询 URL").Value(&cfg.IPURL).Validate(validateEndpoint),
			huh.NewInput().Title("放行 URL").Value(&cfg.OnURL).Validate(validateEndpoint),
			huh.NewInput().Title("注销 URL").Value(&cfg.OffURL).Validate(validateEndpoint),
		),
		huh.NewGroup(
			huh.NewInput().Title("检查间隔（秒）").Value(&check).Validate(validateSeconds),
			huh.NewInput().Title("强制续期间隔（秒）").Value(&renew).Validate(validateSeconds),
			huh.NewConfirm().Title("强制 IPv4？").Value(&cfg.ForceIPv4),
			huh.NewConfirm().Title("退出时注销放行？").Value(&cfg.OffOnExit),
		),
	).Run(); err != nil {
		return cfg, err
	}
	cfg.CheckIntervalSec, _ = strconv.ParseInt(strings.TrimSpace(check), 10, 64)
	cfg.ForceRenewSec, _ = strconv.ParseInt(strings.TrimSpace(renew), 10, 64)
	return cfg, nil
}
