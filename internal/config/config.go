package config

import (
	"errors"
	"fmt"
	"net"
	"strings"
)

const CurrentVersion = 1

type Config struct {
	Version          int             `json:"version"`
	Mode             string          `json:"mode"`
	MixedListen      string          `json:"mixedListen"`
	AllowLAN         bool            `json:"allowLAN"`
	AutoSystemProxy  bool            `json:"autoSystemProxy"`
	StartWithWindows bool            `json:"startWithWindows"`
	SelectedWorkerID string          `json:"selectedWorkerId"`
	Workers          []WorkerProfile `json:"workers"`
	Rules            []Rule          `json:"rules"`
}

type WorkerProfile struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Server    string `json:"server"`
	ServerIP  string `json:"serverIp"`
	Token     string `json:"token"`
	DoH       string `json:"doh"`
	ECHDomain string `json:"echDomain"`
}

type Rule struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Value     string `json:"value"`
	Action    string `json:"action"`
	Enabled   bool   `json:"enabled"`
	NoResolve bool   `json:"noResolve"`
}

func Default() Config {
	workerID := "worker-default"
	return Config{
		Version:          CurrentVersion,
		Mode:             "rule",
		MixedListen:      "127.0.0.1:30000",
		SelectedWorkerID: workerID,
		Workers: []WorkerProfile{{
			ID:        workerID,
			Name:      "默认节点",
			Server:    "example.com:443",
			ServerIP:  "",
			Token:     "",
			DoH:       "https://dns.alidns.com/dns-query",
			ECHDomain: "cloudflare-ech.com",
		}},
		Rules: []Rule{
			{ID: "rule-private-10", Type: "IP-CIDR", Value: "10.0.0.0/8", Action: "DIRECT", Enabled: true, NoResolve: true},
			{ID: "rule-private-172", Type: "IP-CIDR", Value: "172.16.0.0/12", Action: "DIRECT", Enabled: true, NoResolve: true},
			{ID: "rule-private-192", Type: "IP-CIDR", Value: "192.168.0.0/16", Action: "DIRECT", Enabled: true, NoResolve: true},
			{ID: "rule-local", Type: "DOMAIN-SUFFIX", Value: "local", Action: "DIRECT", Enabled: true},
			{ID: "rule-cn", Type: "GEOIP", Value: "CN", Action: "DIRECT", Enabled: true},
			{ID: "rule-match", Type: "MATCH", Value: "", Action: "ECH", Enabled: true},
		},
	}
}

func (c Config) SelectedWorker() (WorkerProfile, bool) {
	for _, worker := range c.Workers {
		if worker.ID == c.SelectedWorkerID {
			return worker, true
		}
	}
	if len(c.Workers) > 0 {
		return c.Workers[0], true
	}
	return WorkerProfile{}, false
}

func (c *Config) Normalize() {
	if c.Version == 0 {
		c.Version = CurrentVersion
	}
	if c.Mode == "" {
		c.Mode = "rule"
	}
	if c.MixedListen == "" {
		c.MixedListen = "127.0.0.1:30000"
	}
	for i := range c.Workers {
		if c.Workers[i].DoH == "" {
			c.Workers[i].DoH = "https://dns.alidns.com/dns-query"
		}
		if c.Workers[i].ECHDomain == "" {
			c.Workers[i].ECHDomain = "cloudflare-ech.com"
		}
	}
	if c.SelectedWorkerID == "" && len(c.Workers) > 0 {
		c.SelectedWorkerID = c.Workers[0].ID
	}
}

func (c Config) Validate() error {
	switch strings.ToLower(c.Mode) {
	case "rule", "global", "direct":
	default:
		return fmt.Errorf("不支持的运行模式: %s", c.Mode)
	}

	host, _, err := net.SplitHostPort(c.MixedListen)
	if err != nil {
		return fmt.Errorf("监听地址无效: %w", err)
	}
	if !c.AllowLAN && host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return errors.New("未开启局域网访问时，监听地址必须是本机地址")
	}

	worker, ok := c.SelectedWorker()
	if !ok {
		return errors.New("至少需要配置一个 ECH 节点")
	}
	if strings.TrimSpace(worker.Server) == "" {
		return errors.New("当前 ECH 节点没有填写服务地址")
	}
	return nil
}
