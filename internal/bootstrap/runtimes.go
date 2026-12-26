package bootstrap

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/logger"
)

// 本地二进制与 Docker 一样使用面板专属的 Mise 目录。显式配置的部署保留原环境。
func configureRuntimes() string {
	if os.Getenv("MISE_DATA_DIR") != "" || os.Getenv("MISE_CONFIG_DIR") != "" || os.Getenv("MISE_GLOBAL_CONFIG_FILE") != "" {
		return ""
	}
	dir := filepath.Join(constant.ResolveAppRootDir(), "envs", "mise")
	os.Setenv("MISE_DATA_DIR", dir)
	os.Setenv("MISE_CONFIG_DIR", dir)
	os.Setenv("MISE_STATE_DIR", filepath.Join(dir, "state"))
	os.Setenv("MISE_GLOBAL_CONFIG_FILE", filepath.Join(dir, "config.toml"))
	os.Setenv("MISE_AUTO_INSTALL", "false")
	os.Setenv("MISE_EXEC_AUTO_INSTALL", "false")

	// 从已激活 Mise 的终端启动时，避免任务意外使用宿主机的其他运行时。
	paths := []string{filepath.Join(dir, "shims")}
	home, _ := os.UserHomeDir()
	host := filepath.Join(home, ".local", "share", "mise")
	for _, path := range filepath.SplitList(os.Getenv("PATH")) {
		if path == filepath.Join(host, "shims") || strings.HasPrefix(path, filepath.Join(host, "installs")+string(os.PathSeparator)) {
			continue
		}
		paths = append(paths, path)
	}
	os.Setenv("PATH", strings.Join(paths, string(os.PathListSeparator)))
	return dir
}

// 仅在首次启动服务时安装。之后以面板里的版本和卸载选择为准。
func installDefaultRuntimes(dir string) error {
	if dir == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, "config.toml")); !os.IsNotExist(err) {
		return err
	}
	if _, err := exec.LookPath("mise"); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	logger.Info("[Languages] 首次启动，正在安装 Node.js 和 Python")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "mise", "use", "-g", "--pin", "node@24", "python@3.14")
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
