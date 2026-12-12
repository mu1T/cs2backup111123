//go:build windows

package settings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	windowsRunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName = "CS2ConfigBackup"
	autoStartFlag      = "--autostart"
)

func readAutoStartOS() (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, windowsRunKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer k.Close()

	val, _, err := k.GetStringValue(autoStartValueName)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return strings.TrimSpace(val) != "", nil
}

func applyAutoStartOS(enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, windowsRunKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开开机自启动注册表项失败: %w", err)
	}
	defer k.Close()

	if !enabled {
		if err := k.DeleteValue(autoStartValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return fmt.Errorf("移除开机自启动项失败: %w", err)
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	if abs, absErr := filepath.Abs(exePath); absErr == nil {
		exePath = abs
	}
	cmd := fmt.Sprintf(`"%s" %s`, exePath, autoStartFlag)
	if err := k.SetStringValue(autoStartValueName, cmd); err != nil {
		return fmt.Errorf("写入开机自启动项失败: %w", err)
	}
	return nil
}
