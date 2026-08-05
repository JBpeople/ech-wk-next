//go:build windows

package sysproxy

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

const internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type backup struct {
	ProxyEnable   uint64 `json:"proxyEnable"`
	ProxyServer   string `json:"proxyServer"`
	ProxyOverride string `json:"proxyOverride"`
}

type windowsController struct {
	mu         sync.Mutex
	backupPath string
	enabled    bool
}

func newPlatformController(configDir string) Controller {
	backupPath := filepath.Join(configDir, "system-proxy-backup.json")
	_, err := os.Stat(backupPath)
	return &windowsController{backupPath: backupPath, enabled: err == nil}
}

func (c *windowsController) Enable(listen string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.enabled {
		return nil
	}
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return err
	}
	if host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	proxyAddress := net.JoinHostPort(host, port)

	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()

	previous := backup{}
	previous.ProxyEnable, _, _ = key.GetIntegerValue("ProxyEnable")
	previous.ProxyServer, _, _ = key.GetStringValue("ProxyServer")
	previous.ProxyOverride, _, _ = key.GetStringValue("ProxyOverride")
	data, err := json.Marshal(previous)
	if err != nil {
		return err
	}
	if err := os.WriteFile(c.backupPath, data, 0o600); err != nil {
		return err
	}

	if err := key.SetStringValue("ProxyServer", proxyAddress); err != nil {
		return err
	}
	if err := key.SetStringValue("ProxyOverride", "localhost;127.*;10.*;172.16.*;172.17.*;172.18.*;172.19.*;172.20.*;172.21.*;172.22.*;172.23.*;172.24.*;172.25.*;172.26.*;172.27.*;172.28.*;172.29.*;172.30.*;172.31.*;192.168.*;<local>"); err != nil {
		return err
	}
	if err := key.SetDWordValue("ProxyEnable", 1); err != nil {
		return err
	}
	notifyInternetSettings()
	c.enabled = true
	return nil
}

func (c *windowsController) Disable() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, err := os.ReadFile(c.backupPath)
	if os.IsNotExist(err) {
		c.enabled = false
		return nil
	}
	if err != nil {
		return err
	}
	var previous backup
	if err := json.Unmarshal(data, &previous); err != nil {
		return err
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, internetSettings, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.SetDWordValue("ProxyEnable", uint32(previous.ProxyEnable)); err != nil {
		return err
	}
	if previous.ProxyServer == "" {
		_ = key.DeleteValue("ProxyServer")
	} else if err := key.SetStringValue("ProxyServer", previous.ProxyServer); err != nil {
		return err
	}
	if previous.ProxyOverride == "" {
		_ = key.DeleteValue("ProxyOverride")
	} else if err := key.SetStringValue("ProxyOverride", previous.ProxyOverride); err != nil {
		return err
	}
	notifyInternetSettings()
	_ = os.Remove(c.backupPath)
	c.enabled = false
	return nil
}

func (c *windowsController) Enabled() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.enabled }

func notifyInternetSettings() {
	wininet := syscall.NewLazyDLL("wininet.dll")
	procedure := wininet.NewProc("InternetSetOptionW")
	if procedure.Find() != nil {
		return
	}
	_, _, _ = procedure.Call(0, 39, 0, 0)
	_, _, _ = procedure.Call(0, 37, 0, 0)
}
