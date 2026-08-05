package main

import (
	"context"
	"log"
	"os"
	"slices"
	"sync/atomic"

	"echwk/internal/config"
	"echwk/internal/core"
	"echwk/internal/logbuf"
	"echwk/internal/telemetry"
	"echwk/internal/tray"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx         context.Context
	manager     *core.Manager
	tray        *tray.Manager
	trayStarted atomic.Bool
	quitting    atomic.Bool
	autostart   bool
}

func NewApp() (*App, error) {
	store, err := config.NewStore()
	if err != nil {
		return nil, err
	}
	cfg, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &App{manager: core.NewManager(store, cfg)}, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.autostart = slices.Contains(os.Args, "--autostart")
	a.tray = tray.New(
		func() {
			runtime.WindowUnminimise(a.ctx)
			runtime.WindowShow(a.ctx)
		},
		func() {
			if a.manager.State().Running {
				a.Stop()
			} else if err := a.Start(); err != nil {
				log.Printf("从托盘启动代理失败: %v", err)
			}
		},
		func() {
			a.quitting.Store(true)
			runtime.Quit(a.ctx)
		},
	)
	if err := a.tray.Start(); err != nil {
		log.Printf("启动系统托盘失败: %v", err)
	} else {
		a.trayStarted.Store(true)
		a.tray.SetRunning(a.manager.State().Running)
	}
}

func (a *App) domReady(ctx context.Context) {
	if !a.autostart {
		return
	}
	runtime.WindowHide(ctx)
	go func() {
		if err := a.Start(); err != nil {
			log.Printf("开机自动启动代理失败: %v", err)
		}
	}()
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting.Load() || !a.trayStarted.Load() || a.tray == nil || !a.tray.Alive() {
		return false
	}
	runtime.WindowHide(ctx)
	return true
}

func (a *App) shutdown(context.Context) {
	if a.tray != nil {
		a.tray.Stop()
	}
	a.manager.Stop()
}

func (a *App) GetConfig() config.Config           { return a.manager.Config() }
func (a *App) SaveConfig(cfg config.Config) error { return a.manager.SaveConfig(cfg) }
func (a *App) Start() error {
	if err := a.manager.Start(); err != nil {
		return err
	}
	if a.tray != nil {
		a.tray.SetRunning(true)
	}
	return nil
}
func (a *App) Stop() {
	a.manager.Stop()
	if a.tray != nil {
		a.tray.SetRunning(false)
	}
}
func (a *App) SetMode(mode string) error              { return a.manager.SetMode(mode) }
func (a *App) SetSystemProxy(enabled bool) error      { return a.manager.SetSystemProxy(enabled) }
func (a *App) GetState() core.State                   { return a.manager.State() }
func (a *App) GetConnections() []telemetry.Connection { return a.manager.Connections() }
func (a *App) GetLogs() []logbuf.Entry                { return a.manager.Logs() }
func (a *App) ClearLogs()                             { a.manager.ClearLogs() }
func (a *App) TestWorker(id string) (int64, error)    { return a.manager.TestWorker(id) }
