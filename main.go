package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"os"
	"os/signal"
	"runtime"

	"github.com/charmbracelet/huh"
	"github.com/kardianos/service"
)

const usage = `用法：knocker-client [-c 配置文件] [子命令]
无子命令时打开 TUI。

  run        运行守护循环
  knock      查询公网 IP 并立即放行
  off        注销当前公网 IP 的放行
  install    安装并启动后台服务
  uninstall  停止并卸载后台服务
  start      启动后台服务
  stop       停止后台服务
  restart    重启后台服务
  status     查询后台服务
  version    显示版本（也可使用 -v 或 --version）
`

var version = "dev"
var windowsStandaloneConsole = func() bool { return false }

func main() {
	pauseOnError := len(os.Args) == 1 && windowsStandaloneConsole()
	err := runCLI(os.Args[1:])
	if err == nil || errors.Is(err, huh.ErrUserAborted) {
		return
	}
	fmt.Fprintln(os.Stderr, "错误：", err)
	if pauseOnError {
		fmt.Fprint(os.Stderr, "按回车退出…")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(1)
}

func parseCLI(args []string) (command, override string, err error) {
	flags := flag.NewFlagSet("knocker-client", flag.ContinueOnError)
	flags.Usage = func() { fmt.Fprint(flags.Output(), usage) }
	flags.StringVar(&override, "c", "", "配置文件路径")
	var showVersion bool
	flags.BoolVar(&showVersion, "v", false, "显示版本")
	flags.BoolVar(&showVersion, "version", false, "显示版本")
	if err := flags.Parse(args); err != nil {
		return "", "", err
	}
	command = flags.Arg(0)
	if flags.NArg() > 1 {
		if err := flags.Parse(flags.Args()[1:]); err != nil {
			return "", "", err
		}
		if flags.NArg() != 0 {
			return "", "", errors.New("子命令不接受额外位置参数")
		}
	}
	if showVersion {
		command = "version"
	}
	return command, override, nil
}

func runCLI(args []string) error {
	command, override, err := parseCLI(args)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil {
		return err
	}
	switch command {
	case "version":
		fmt.Println("knocker-client", version)
		return nil
	case "", "run", "knock", "off", "install", "uninstall", "start", "stop", "restart", "status":
	default:
		return fmt.Errorf("未知子命令 %q，可使用 -h 查看帮助", command)
	}
	path, err := configPath(override)
	if err != nil {
		return err
	}
	var cfg config
	migrateLegacy := false
	switch command {
	case "", "knock", "off", "install":
		cfg, err = loadConfig(path)
		if command == "" && errors.Is(err, os.ErrNotExist) {
			err = nil
			if runtime.GOOS == "windows" && override == "" {
				if legacyPath, pathErr := userConfigPath(); pathErr == nil {
					if old, loadErr := loadConfig(legacyPath); loadErr == nil && old.validateReady() == nil {
						cfg, migrateLegacy = old, true
					}
				}
			}
		}
		if err != nil {
			return fmt.Errorf("读取配置: %w", err)
		}
		if command != "" {
			if err := cfg.validateReady(); err != nil {
				return err
			}
		}
	}

	switch command {
	case "":
		return runTUI(path, cfg, migrateLegacy)
	case "knock", "off":
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		_, message, err := manualAction(ctx, newKnockClient(cfg), command)
		if err == nil {
			fmt.Println(message)
		}
		return err
	case "run":
		program := &daemonProgram{path: path}
		s, err := newService(path, program)
		if err != nil {
			return err
		}
		return s.Run()
	default:
		s, err := newService(path, &daemonProgram{})
		if err != nil {
			return err
		}
		if command == "status" {
			status, err := serviceStatus(s)
			fmt.Println(serviceStatusText(status, err))
			fmt.Println(snapshotText(path))
			if errors.Is(err, service.ErrNotInstalled) {
				return nil
			}
			return err
		}
		if err := serviceAction(s, command); err != nil {
			return err
		}
		fmt.Printf("KnockerClient %s 完成\n", command)
		return nil
	}
}

func manualAction(ctx context.Context, client *knockClient, action string) (netip.Addr, string, error) {
	if action == "off" {
		if err := client.off(ctx); err != nil {
			return netip.Addr{}, "", err
		}
		return netip.Addr{}, "已注销当前公网 IP 的放行", nil
	}
	ip, err := client.knock(ctx)
	if err != nil {
		return ip, "", err
	}
	return ip, fmt.Sprintf("已放行公网 IP %s", ip), nil
}
