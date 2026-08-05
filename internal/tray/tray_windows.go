//go:build windows

package tray

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDestroy       = 0x0002
	wmClose         = 0x0010
	wmCommand       = 0x0111
	wmContextMenu   = 0x007B
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205
	wmApp           = 0x8000
	wmTrayCallback  = wmApp + 1

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	menuShow       = 1001
	menuToggle     = 1002
	menuQuit       = 1003
	appIconID      = 3
	defaultAppIcon = 32512
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	shell32                 = windows.NewLazySystemDLL("shell32.dll")
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procRegisterClassExW    = user32.NewProc("RegisterClassExW")
	procCreateWindowExW     = user32.NewProc("CreateWindowExW")
	procDefWindowProcW      = user32.NewProc("DefWindowProcW")
	procDestroyWindow       = user32.NewProc("DestroyWindow")
	procGetMessageW         = user32.NewProc("GetMessageW")
	procTranslateMessage    = user32.NewProc("TranslateMessage")
	procDispatchMessageW    = user32.NewProc("DispatchMessageW")
	procPostQuitMessage     = user32.NewProc("PostQuitMessage")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procLoadIconW           = user32.NewProc("LoadIconW")
	procCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	procAppendMenuW         = user32.NewProc("AppendMenuW")
	procTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	procDestroyMenu         = user32.NewProc("DestroyMenu")
	procGetCursorPos        = user32.NewProc("GetCursorPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procRegisterWindowMsgW  = user32.NewProc("RegisterWindowMessageW")
	procGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	procShellNotifyIconW    = shell32.NewProc("Shell_NotifyIconW")
	activeManager           atomic.Pointer[Manager]
)

type Manager struct {
	onShow   func()
	onToggle func()
	onQuit   func()
	running  atomic.Bool
	hwnd     atomic.Uintptr

	ready          chan struct{}
	done           chan struct{}
	startOnce      sync.Once
	stopOnce       sync.Once
	initErr        error
	taskbarCreated uint32
}

type wndClassEx struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     windows.Handle
	HIcon         windows.Handle
	HCursor       windows.Handle
	HbrBackground windows.Handle
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       windows.Handle
}

type point struct{ X, Y int32 }

type message struct {
	HWnd    windows.Handle
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type notifyIconData struct {
	CbSize           uint32
	HWnd             windows.Handle
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            windows.Handle
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	Version          uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     windows.Handle
}

func New(onShow, onToggle, onQuit func()) *Manager {
	return &Manager{onShow: onShow, onToggle: onToggle, onQuit: onQuit, ready: make(chan struct{}), done: make(chan struct{})}
}

func (m *Manager) Start() error {
	m.startOnce.Do(func() { go m.run() })
	select {
	case <-m.ready:
		return m.initErr
	case <-time.After(5 * time.Second):
		return fmt.Errorf("创建 Windows 托盘图标超时")
	}
}

func (m *Manager) Stop() {
	m.stopOnce.Do(func() {
		if hwnd := m.hwnd.Load(); hwnd != 0 {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
		}
	})
	select {
	case <-m.done:
	case <-time.After(2 * time.Second):
	}
}

func (m *Manager) SetRunning(running bool) {
	m.running.Store(running)
	if hwnd := m.hwnd.Load(); hwnd != 0 {
		m.updateTooltip(windows.Handle(hwnd))
	}
}

// Alive reports whether the tray window and its message loop are still active.
func (m *Manager) Alive() bool {
	if m.hwnd.Load() == 0 {
		return false
	}
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func (m *Manager) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer m.hwnd.Store(0)
	defer close(m.done)
	activeManager.Store(m)
	defer activeManager.CompareAndSwap(m, nil)

	instance, _, callErr := procGetModuleHandleW.Call(0)
	if instance == 0 {
		m.initErr = fmt.Errorf("获取程序实例失败: %v", callErr)
		close(m.ready)
		return
	}
	className, _ := windows.UTF16PtrFromString("ECHWorkersNextTrayWindow")
	windowName, _ := windows.UTF16PtrFromString("ECH Workers Next Tray")
	windowClass := wndClassEx{
		CbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		LpfnWndProc:   syscall.NewCallback(windowProc),
		HInstance:     windows.Handle(instance),
		LpszClassName: className,
	}
	atom, _, registerErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&windowClass)))
	if atom == 0 {
		m.initErr = fmt.Errorf("注册托盘窗口失败: %v", registerErr)
		close(m.ready)
		return
	}
	hwnd, _, createErr := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(windowName)), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		m.initErr = fmt.Errorf("创建托盘窗口失败: %v", createErr)
		close(m.ready)
		return
	}
	m.hwnd.Store(hwnd)
	taskbarMessageName, _ := windows.UTF16PtrFromString("TaskbarCreated")
	taskbarCreated, _, _ := procRegisterWindowMsgW.Call(uintptr(unsafe.Pointer(taskbarMessageName)))
	m.taskbarCreated = uint32(taskbarCreated)
	if err := m.addIcon(windows.Handle(hwnd)); err != nil {
		m.initErr = err
		procDestroyWindow.Call(hwnd)
		close(m.ready)
		return
	}
	close(m.ready)

	var msg message
	for {
		result, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (m *Manager) addIcon(hwnd windows.Handle) error {
	icon := loadAppIcon()
	data := notifyIconData{CbSize: uint32(unsafe.Sizeof(notifyIconData{})), HWnd: hwnd, UID: 1, UFlags: nifMessage | nifIcon | nifTip, UCallbackMessage: wmTrayCallback, HIcon: windows.Handle(icon)}
	copyUTF16(data.SzTip[:], m.tooltip())
	result, _, callErr := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&data)))
	if result == 0 {
		return fmt.Errorf("添加托盘图标失败: %v", callErr)
	}
	return nil
}

func loadAppIcon() uintptr {
	instance, _, _ := procGetModuleHandleW.Call(0)
	if instance != 0 {
		if icon, _, _ := procLoadIconW.Call(instance, appIconID); icon != 0 {
			return icon
		}
	}
	icon, _, _ := procLoadIconW.Call(0, defaultAppIcon)
	return icon
}

func (m *Manager) removeIcon(hwnd windows.Handle) {
	data := notifyIconData{CbSize: uint32(unsafe.Sizeof(notifyIconData{})), HWnd: hwnd, UID: 1}
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&data)))
}

func (m *Manager) updateTooltip(hwnd windows.Handle) {
	data := notifyIconData{CbSize: uint32(unsafe.Sizeof(notifyIconData{})), HWnd: hwnd, UID: 1, UFlags: nifTip}
	copyUTF16(data.SzTip[:], m.tooltip())
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&data)))
}

func (m *Manager) tooltip() string {
	if m.running.Load() {
		return "ECH Workers Next · 运行中"
	}
	return "ECH Workers Next · 已停止"
}

func (m *Manager) showMenu(hwnd windows.Handle) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	appendMenu(menu, mfString, menuShow, "显示主窗口")
	label := "启动代理"
	if m.running.Load() {
		label = "停止代理"
	}
	appendMenu(menu, mfString, menuToggle, label)
	appendMenu(menu, mfSeparator, 0, "")
	appendMenu(menu, mfString, menuQuit, "退出 ECH Workers Next")
	var cursor point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
	procSetForegroundWindow.Call(uintptr(hwnd))
	command, _, _ := procTrackPopupMenu.Call(menu, tpmRightButton|tpmReturnCmd, uintptr(cursor.X), uintptr(cursor.Y), 0, uintptr(hwnd), 0)
	m.handleCommand(uint16(command))
}

func (m *Manager) handleCommand(command uint16) {
	switch command {
	case menuShow:
		if m.onShow != nil {
			go m.onShow()
		}
	case menuToggle:
		if m.onToggle != nil {
			go m.onToggle()
		}
	case menuQuit:
		if m.onQuit != nil {
			go m.onQuit()
		}
	}
}

func appendMenu(menu, flags, id uintptr, label string) {
	var labelPtr *uint16
	if label != "" {
		labelPtr, _ = windows.UTF16PtrFromString(label)
	}
	procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(labelPtr)))
}

func copyUTF16(destination []uint16, value string) {
	encoded, _ := windows.UTF16FromString(value)
	copy(destination, encoded)
}

func windowProc(hwnd windows.Handle, message uint32, wParam, lParam uintptr) uintptr {
	m := activeManager.Load()
	if m != nil && message == m.taskbarCreated {
		_ = m.addIcon(hwnd)
		return 0
	}
	switch message {
	case wmTrayCallback:
		if m == nil {
			break
		}
		switch uint32(lParam) {
		case wmLButtonUp, wmLButtonDblClk:
			m.handleCommand(menuShow)
		case wmRButtonUp, wmContextMenu:
			m.showMenu(hwnd)
		}
		return 0
	case wmCommand:
		if m != nil {
			m.handleCommand(uint16(wParam & 0xffff))
		}
		return 0
	case wmClose:
		if m != nil {
			m.removeIcon(hwnd)
		}
		procDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(message), wParam, lParam)
	return result
}
