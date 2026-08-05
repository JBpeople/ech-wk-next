//go:build !windows

package tray

type Manager struct{}

func New(func(), func(), func()) *Manager { return &Manager{} }
func (*Manager) Start() error             { return nil }
func (*Manager) Stop()                    {}
func (*Manager) SetRunning(bool)          {}
func (*Manager) Alive() bool              { return false }
