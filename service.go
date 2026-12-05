package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kardianos/service"
)

type daemonProgram struct {
	path   string
	cancel context.CancelFunc
	done   chan struct{}
}

func (p *daemonProgram) Start(s service.Service) error {
	var logger service.Logger = service.ConsoleLogger
	// systemd captures both streams in the journal, even on systems without a syslog socket.
	if !service.Interactive() && s.Platform() != "linux-systemd" {
		var err error
		logger, err = s.SystemLogger(nil)
		if err != nil {
			logger = service.ConsoleLogger
			_ = logger.Warning("无法打开系统日志: ", err.Error())
		}
	}
	cfg, err := loadConfig(p.path)
	if err == nil {
		err = cfg.validateReady()
	}
	if err != nil {
		err = fmt.Errorf("守护进程配置: %w", err)
		snapshot, _ := readSnapshot(p.path)
		snapshot.record(daemonState{}, false, err, time.Now())
		_ = writeJSON(statePath(p.path), snapshot)
		if !service.Interactive() {
			_ = logger.Error(err.Error())
		}
		return err
	}
	client := newKnockClient(cfg)
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel, p.done = cancel, make(chan struct{})
	go func() {
		defer close(p.done)
		client.runDaemon(ctx, logger, p.path)
	}()
	return nil
}

func (p *daemonProgram) Stop(service.Service) error {
	p.cancel()
	<-p.done
	return nil
}

func newService(path string, program *daemonProgram) (service.Service, error) {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	settings := &service.Config{
		Name:        "KnockerClient",
		DisplayName: "M2Kar Knocker Client",
		Description: "Automatically updates public IP whitelist on IP change.",
		Arguments:   []string{"-c", absolutePath, "run"},
		Option: service.KeyValue{
			"UserService": runtime.GOOS == "darwin",
			"RunAtLoad":   true,
		},
	}
	return service.New(program, settings)
}

func serviceStatus(s service.Service) (service.Status, error) {
	status, err := s.Status()
	if s.Platform() == "linux-systemd" && err != nil && err.Error() == "service in failed state" {
		// systemd can start or uninstall a unit in the failed state.
		return service.StatusStopped, nil
	}
	return status, err
}

func serviceAction(s service.Service, action string) (err error) {
	defer func() { err = servicePermissionError(err) }()
	switch action {
	case "install":
		if runtime.GOOS == "darwin" {
			executable, err := os.Executable()
			if err != nil {
				return err
			}
			resolved, err := filepath.EvalSymlinks(executable)
			if err != nil {
				return err
			}
			if strings.HasPrefix(resolved, "/Volumes/") || strings.Contains(resolved, "/AppTranslocation/") {
				return errors.New("请先将 Knocker Client 拖入「应用程序」文件夹，从那里打开再安装后台服务")
			}
		}
		if err := s.Install(); err != nil {
			return err
		}
		if err := s.Start(); err != nil {
			return fmt.Errorf("服务已安装，启动失败，可使用 start 重试: %w", err)
		}
	case "uninstall":
		status, err := serviceStatus(s)
		if errors.Is(err, service.ErrNotInstalled) {
			return nil
		}
		if err != nil {
			return err
		}
		if status == service.StatusRunning {
			if err := s.Stop(); err != nil {
				return fmt.Errorf("停止服务: %w", err)
			}
		}
		return s.Uninstall()
	case "start":
		return s.Start()
	case "stop":
		return s.Stop()
	case "restart":
		status, err := serviceStatus(s)
		if err != nil {
			return err
		}
		if status == service.StatusStopped {
			return s.Start()
		}
		return s.Restart()
	default:
		return fmt.Errorf("未知服务操作 %q", action)
	}
	return nil
}

func servicePermissionError(err error) error {
	if err != nil && runtime.GOOS == "windows" && (errors.Is(err, os.ErrPermission) ||
		strings.Contains(strings.ToLower(err.Error()), "access is denied")) {
		return errors.New("权限不足：请在开始菜单右键 Knocker Client 选择「以管理员身份运行」，或从管理员终端重新执行服务命令。")
	}
	return err
}

func serviceStatusText(status service.Status, err error) string {
	switch {
	case errors.Is(err, service.ErrNotInstalled):
		return "未安装"
	case err != nil:
		return fmt.Sprintf("查询失败（%v）", err)
	case status == service.StatusRunning:
		return "运行中"
	case status == service.StatusStopped:
		return "未启动"
	default:
		return "未知"
	}
}
