package main

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func fatalError(err error) {
	log.Print(err)
	win.MessageBox(0, wide(err.Error()), wide("TAKT"), win.MB_ICONERROR|win.MB_OK)
}
func openWindow(u string) {
	if !win.ShellExecute(0, wide("open"), wide(u), nil, nil, win.SW_SHOWNORMAL) {
		fatalError(errors.New("Open " + u + " in a browser"))
	}
}
func havePicker() bool { return true }
func (c Config) pickSubtitle(ctx context.Context) subtitleChoice {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	buf := make([]uint16, 32768)
	filter := utf16.Encode([]rune("Subtitles\x00*.srt;*.ass;*.ssa;*.vtt\x00\x00"))
	req := win.OPENFILENAME{LpstrFile: &buf[0], NMaxFile: uint32(len(buf)), LpstrFilter: &filter[0], LpstrTitle: wide("TAKT   /   SUBTITLES"), Flags: win.OFN_FILEMUSTEXIST | win.OFN_PATHMUSTEXIST | win.OFN_NOCHANGEDIR | win.OFN_EXPLORER}
	req.LStructSize = uint32(unsafe.Sizeof(req))
	if !win.GetOpenFileName(&req) || ctx.Err() != nil {
		return subtitleChoice{}
	}
	return c.openSubtitle(windows.UTF16ToString(buf))
}

func trayMenu(h win.HWND, address string, stop context.CancelFunc) {
	menu := win.CreatePopupMenu()
	defer win.DestroyMenu(menu)
	for i, label := range []string{"Open TAKT", "Proxy settings", "Exit TAKT"} {
		item := win.MENUITEMINFO{FMask: win.MIIM_ID | win.MIIM_STRING, WID: uint32(i + 1), DwTypeData: wide(label)}
		item.CbSize = uint32(unsafe.Sizeof(item))
		win.InsertMenuItem(menu, uint32(i), true, &item)
	}
	var pt win.POINT
	win.GetCursorPos(&pt)
	win.SetForegroundWindow(h)
	choice := win.TrackPopupMenu(menu, win.TPM_RIGHTBUTTON|win.TPM_RETURNCMD, pt.X, pt.Y, 0, h, nil)
	win.PostMessage(h, win.WM_NULL, 0, 0)
	switch choice {
	case 1:
		go openWindow(address)
	case 2:
		go openWindow(address + "/?view=proxy")
	case 3:
		stop()
	}
}

// A hidden top-level window receives TaskbarCreated when Explorer restarts.
// The message queue and WndProc must stay on the same OS thread.
func desktopLoop(ctx context.Context, stop context.CancelFunc, address string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const message = win.WM_APP + 7
	restore := win.RegisterWindowMessage(wide("TaskbarCreated"))
	instance := win.GetModuleHandle(nil)
	icon := win.HICON(win.LoadImage(0, wide(filepath.Join(appRoot, "runtime", "takt.ico")), win.IMAGE_ICON, 0, 0, win.LR_LOADFROMFILE|win.LR_DEFAULTSIZE))
	if icon == 0 {
		icon = win.LoadIcon(0, win.MAKEINTRESOURCE(win.IDI_APPLICATION))
	} else {
		defer win.DestroyIcon(icon)
	}
	ni := win.NOTIFYICONDATA{UID: 1, UFlags: win.NIF_ICON | win.NIF_TIP | win.NIF_MESSAGE, HIcon: icon, UCallbackMessage: message}
	ni.CbSize = uint32(unsafe.Sizeof(ni))
	copy(ni.SzTip[:], utf16.Encode([]rune("TAKT")))
	proc := syscall.NewCallback(func(h win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case message:
			switch l {
			case win.WM_LBUTTONUP:
				go openWindow(address)
			case win.WM_RBUTTONUP, win.WM_CONTEXTMENU:
				trayMenu(h, address, stop)
			}
		case restore:
			if ni.HWnd != 0 {
				win.Shell_NotifyIcon(win.NIM_ADD, &ni)
			}
		case win.WM_CLOSE, win.WM_ENDSESSION:
			if msg == win.WM_CLOSE || w != 0 {
				stop()
				win.DestroyWindow(h)
			}
		case win.WM_DESTROY:
			win.Shell_NotifyIcon(win.NIM_DELETE, &ni)
			win.PostQuitMessage(0)
		default:
			return win.DefWindowProc(h, msg, w, l)
		}
		return 0
	})
	class := win.WNDCLASSEX{LpfnWndProc: proc, HInstance: instance, LpszClassName: wide("TAKT.Desktop"), HIcon: icon}
	class.CbSize = uint32(unsafe.Sizeof(class))
	if win.RegisterClassEx(&class) == 0 {
		fatalError(errors.New("Tray registration failed"))
		return
	}
	h := win.CreateWindowEx(0, class.LpszClassName, wide("TAKT"), 0, 0, 0, 0, 0, 0, 0, instance, nil)
	if h == 0 {
		fatalError(errors.New("Tray window unavailable"))
		return
	}
	ni.HWnd = h
	if !win.Shell_NotifyIcon(win.NIM_ADD, &ni) {
		log.Print("Tray unavailable, waiting for Explorer")
	}
	go func() { <-ctx.Done(); win.PostMessage(h, win.WM_CLOSE, 0, 0) }()
	var msg win.MSG
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}
