package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"echwk/internal/autostart"
	"echwk/internal/config"
	"echwk/internal/logbuf"
	"echwk/internal/proxy"
	"echwk/internal/routing"
	"echwk/internal/sysproxy"
	"echwk/internal/telemetry"
	"echwk/internal/transport/ech"
)

type State struct {
	Running            bool   `json:"running"`
	SystemProxyEnabled bool   `json:"systemProxyEnabled"`
	Mode               string `json:"mode"`
	Listen             string `json:"listen"`
	WorkerName         string `json:"workerName"`
	StartedAt          string `json:"startedAt"`
	UptimeSeconds      int64  `json:"uptimeSeconds"`
	ActiveConnections  int    `json:"activeConnections"`
	TotalUpload        uint64 `json:"totalUpload"`
	TotalDownload      uint64 `json:"totalDownload"`
}

type Manager struct {
	mu      sync.RWMutex
	store   *config.Store
	config  config.Config
	logs    *logbuf.Buffer
	tracker *telemetry.Tracker
	proxy   *proxy.Server
	system  sysproxy.Controller
	running bool
	started time.Time
	cancel  context.CancelFunc
}

func NewManager(store *config.Store, cfg config.Config) *Manager {
	return &Manager{
		store: store, config: cfg, logs: logbuf.New(1200), tracker: telemetry.New(),
		system: sysproxy.New(store.Dir()),
	}
}

func (m *Manager) Config() config.Config {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return cloneConfig(m.config)
}
func (m *Manager) Logs() []logbuf.Entry                { return m.logs.List() }
func (m *Manager) ClearLogs()                          { m.logs.Clear() }
func (m *Manager) Connections() []telemetry.Connection { return m.tracker.Connections() }

func (m *Manager) Start() error {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return nil
	}
	cfg := cloneConfig(m.config)
	m.mu.Unlock()
	if err := cfg.Validate(); err != nil {
		return err
	}

	geoDB := m.loadGeoDB(cfg)
	routes, err := routing.NewEngine(cfg.Mode, cfg.Rules, geoDB)
	if err != nil {
		return err
	}
	worker, _ := cfg.SelectedWorker()
	echClient := ech.NewClient(worker, m.logs)
	if strings.ToLower(cfg.Mode) != "direct" {
		prepareCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err = echClient.Prepare(prepareCtx)
		cancel()
		if err != nil {
			return err
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	server := proxy.New(cfg.MixedListen, routes, echClient, m.logs, m.tracker)
	if err := server.Start(ctx); err != nil {
		cancel()
		return err
	}

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		server.Stop()
		cancel()
		return nil
	}
	m.proxy, m.cancel, m.running, m.started = server, cancel, true, time.Now()
	m.mu.Unlock()
	m.logs.Info("ECH Workers Next 已启动，模式：%s", strings.ToUpper(cfg.Mode))
	if cfg.AutoSystemProxy {
		if err := m.SetSystemProxy(true); err != nil {
			m.logs.Warn("自动设置系统代理失败: %v", err)
		}
	}
	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	server, cancel := m.proxy, m.cancel
	m.proxy, m.cancel, m.running = nil, nil, false
	m.mu.Unlock()
	if m.system.Enabled() {
		if err := m.system.Disable(); err != nil {
			m.logs.Warn("恢复系统代理失败: %v", err)
		}
	}
	if cancel != nil {
		cancel()
	}
	if server != nil {
		server.Stop()
	}
	m.logs.Info("代理服务已停止")
}

func (m *Manager) SaveConfig(cfg config.Config) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}
	m.mu.RLock()
	wasRunning := m.running
	proxyWasEnabled := m.system.Enabled()
	m.mu.RUnlock()
	if wasRunning {
		m.Stop()
	}
	if err := m.store.Save(cfg); err != nil {
		return err
	}
	if err := autostart.Set(cfg.StartWithWindows); err != nil {
		m.logs.Warn("更新开机启动失败: %v", err)
	}
	m.mu.Lock()
	m.config = cloneConfig(cfg)
	m.mu.Unlock()
	m.logs.Info("配置已保存")
	if wasRunning {
		if err := m.Start(); err != nil {
			return fmt.Errorf("配置已保存，但重启代理失败: %w", err)
		}
		if proxyWasEnabled && !m.system.Enabled() {
			return m.SetSystemProxy(true)
		}
	}
	return nil
}

func (m *Manager) SetMode(mode string) error {
	cfg := m.Config()
	cfg.Mode = strings.ToLower(mode)
	return m.SaveConfig(cfg)
}

func (m *Manager) SetSystemProxy(enabled bool) error {
	if !enabled {
		if err := m.system.Disable(); err != nil {
			return err
		}
		m.logs.Info("Windows 系统代理已恢复")
		return nil
	}
	m.mu.RLock()
	running, listen := m.running, m.config.MixedListen
	m.mu.RUnlock()
	if !running {
		return fmt.Errorf("请先启动代理服务")
	}
	if err := m.system.Enable(listen); err != nil {
		return err
	}
	m.logs.Info("Windows 系统代理已启用：%s", listen)
	return nil
}

func (m *Manager) State() State {
	m.mu.RLock()
	cfg, running, started := cloneConfig(m.config), m.running, m.started
	m.mu.RUnlock()
	upload, download := m.tracker.Totals()
	worker, _ := cfg.SelectedWorker()
	state := State{
		Running: running, SystemProxyEnabled: m.system.Enabled(), Mode: cfg.Mode,
		Listen: cfg.MixedListen, WorkerName: worker.Name,
		ActiveConnections: len(m.tracker.Connections()), TotalUpload: upload, TotalDownload: download,
	}
	if running {
		state.StartedAt = started.Format("15:04:05")
		state.UptimeSeconds = int64(time.Since(started).Seconds())
	}
	return state
}

func (m *Manager) TestWorker(id string) (int64, error) {
	cfg := m.Config()
	var worker config.WorkerProfile
	found := false
	for _, item := range cfg.Workers {
		if item.ID == id {
			worker, found = item, true
			break
		}
	}
	if !found {
		return 0, fmt.Errorf("没有找到节点")
	}
	client := ech.NewClient(worker, m.logs)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := client.Prepare(ctx); err != nil {
		return 0, err
	}
	duration, err := client.Test(ctx)
	return duration.Milliseconds(), err
}

func (m *Manager) loadGeoDB(cfg config.Config) *routing.GeoDB {
	needsCN := false
	for _, rule := range cfg.Rules {
		if rule.Enabled && strings.EqualFold(rule.Type, "GEOIP") && strings.EqualFold(rule.Value, "CN") {
			needsCN = true
			break
		}
	}
	if !needsCN {
		return nil
	}
	rulesDir := filepath.Join(m.store.Dir(), "rules")
	_ = os.MkdirAll(rulesDir, 0o755)
	v4 := filepath.Join(rulesDir, "chn_ip.txt")
	v6 := filepath.Join(rulesDir, "chn_ip_v6.txt")
	for path, url := range map[string]string{
		v4: "https://raw.githubusercontent.com/mayaxcn/china-ip-list/refs/heads/master/chn_ip.txt",
		v6: "https://raw.githubusercontent.com/mayaxcn/china-ip-list/refs/heads/master/chn_ip_v6.txt",
	} {
		if info, err := os.Stat(path); err == nil && info.Size() > 0 {
			continue
		}
		if err := download(url, path); err != nil {
			m.logs.Warn("下载 %s 失败，GEOIP 规则可能无法命中: %v", filepath.Base(path), err)
		}
	}
	db, err := routing.LoadGeoDB(v4, v6)
	if err != nil {
		m.logs.Warn("加载 GEOIP 数据失败: %v", err)
		return nil
	}
	return db
}

func download(url, path string) error {
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	tmp := path + ".tmp"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, resp.Body)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, path)
}

func cloneConfig(cfg config.Config) config.Config {
	copyCfg := cfg
	copyCfg.Workers = append([]config.WorkerProfile(nil), cfg.Workers...)
	copyCfg.Rules = append([]config.Rule(nil), cfg.Rules...)
	return copyCfg
}
