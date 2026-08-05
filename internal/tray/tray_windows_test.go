//go:build windows

package tray

import (
	"os"
	"testing"
	"time"
)

func TestManagerLifecycleAndCommands(t *testing.T) {
	quit := make(chan struct{}, 1)
	manager := New(nil, nil, func() { quit <- struct{}{} })
	if err := manager.Start(); err != nil {
		if os.Getenv("CI") == "true" {
			t.Skipf("system tray is unavailable in the CI desktop session: %v", err)
		}
		t.Fatalf("start tray: %v", err)
	}
	t.Cleanup(manager.Stop)

	time.Sleep(100 * time.Millisecond)
	if !manager.Alive() {
		t.Fatal("tray message loop exited after startup")
	}

	manager.handleCommand(menuQuit)
	select {
	case <-quit:
	case <-time.After(time.Second):
		t.Fatal("quit menu callback was not invoked")
	}

	manager.Stop()
	if manager.Alive() {
		t.Fatal("tray is still alive after stop")
	}
}
