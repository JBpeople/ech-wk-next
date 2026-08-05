package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Store struct {
	dir  string
	path string
}

func NewStore() (*Store, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("获取程序路径失败: %w", err)
	}
	dir := filepath.Join(filepath.Dir(executable), "data")
	return newStore(dir, legacyConfigDir())
}

func newStore(dir, legacyDir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建便携数据目录失败，请确认程序目录可写: %w", err)
	}
	store := &Store{dir: dir, path: filepath.Join(dir, "config.json")}
	if _, err := os.Stat(store.path); os.IsNotExist(err) {
		if err := migrateLegacyData(legacyDir, dir); err != nil {
			return nil, fmt.Errorf("迁移旧配置失败: %w", err)
		}
	}
	return store, nil
}

func (s *Store) Dir() string { return s.dir }

func (s *Store) Load() (Config, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		cfg := Default()
		return cfg, s.Save(cfg)
	}
	if err != nil {
		return Config{}, fmt.Errorf("读取配置失败: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析配置失败: %w", err)
	}
	cfg.Normalize()
	return cfg, nil
}

func (s *Store) Save(cfg Config) error {
	cfg.Normalize()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("编码配置失败: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("写入临时配置失败: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	return nil
}

func legacyConfigDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "ECHWorkersNext")
}

func migrateLegacyData(sourceDir, destinationDir string) error {
	if sourceDir == "" || filepath.Clean(sourceDir) == filepath.Clean(destinationDir) {
		return nil
	}
	for _, relativePath := range []string{
		"config.json",
		"system-proxy-backup.json",
		filepath.Join("rules", "chn_ip.txt"),
		filepath.Join("rules", "chn_ip_v6.txt"),
	} {
		if err := copyIfPresent(filepath.Join(sourceDir, relativePath), filepath.Join(destinationDir, relativePath)); err != nil {
			return err
		}
	}
	return nil
}

func copyIfPresent(source, destination string) error {
	if _, err := os.Stat(destination); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	data, err := os.ReadFile(source)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destination, data, 0o600)
}
