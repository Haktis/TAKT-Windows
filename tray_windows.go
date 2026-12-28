package main

import (
	"context"
	"errors"
	"log"
	"os"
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
	if os.Getenv("TAKT_UPDATE_PARENT") != "" {
		return
	}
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

func trayMenu(h win.HWND, address string, stop context.CancelFunc, updates *trayUpdates) {
	menu := win.CreatePopupMenu()
	defer win.DestroyMenu(menu)
	state := updates.snapshot()
	type entry struct {
		id       uint32
		label    string
		disabled bool
	}
	rows := []entry{{1, "Open TAKT", false}, {2, "Proxy settings", false}, {4, "What's new", false},
		{0, "", false}, {0, "TAKT " + currentVersion() + "   ·   " + state.text, true}}
	if state.next != nil {
		rows = append(rows, entry{6, "Update to " + state.next.version, state.busy || !updates.idle()})
	}
	rows = append(rows, entry{5, "Check for updates", state.busy}, entry{0, "", false}, entry{3, "Exit TAKT", false})
	for i, row := range rows {
		item := win.MENUITEMINFO{FMask: win.MIIM_ID | win.MIIM_STRING, WID: row.id, DwTypeData: wide(row.label)}
		if row.disabled {
			item.FMask |= win.MIIM_STATE
			item.FState = win.MFS_DISABLED
		}
		if row.label == "" {
			item.FMask = win.MIIM_FTYPE
			item.FType = win.MFT_SEPARATOR
		}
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
	case 4:
		go openWindow(address + "/changelog")
	case 5:
		updates.check()
	case 6:
		updates.install(state.next)
	}
}

// A hidden top-level window receives TaskbarCreated when Explorer restarts.
// The message queue and WndProc must stay on the same OS thread.
func desktopLoop(ctx context.Context, stop context.CancelFunc, address string, app *App) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const message = win.WM_APP + 7
	const statusMessage = message + 1
	updates := newTrayUpdates(ctx, app, stop)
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
	updateTip := func() {
		clear(ni.SzTip[:])
		copy(ni.SzTip[:len(ni.SzTip)-1], utf16.Encode([]rune("TAKT "+currentVersion()+" · "+updates.snapshot().text)))
	}
	updateTip()
	proc := syscall.NewCallback(func(h win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case message:
			switch l {
			case win.WM_LBUTTONUP:
				go openWindow(address)
			case win.WM_RBUTTONUP, win.WM_CONTEXTMENU:
				trayMenu(h, address, stop, updates)
			}
		case statusMessage:
			updateTip()
			win.Shell_NotifyIcon(win.NIM_MODIFY, &ni)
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
	updates.notify = func() { win.PostMessage(h, statusMessage, 0, 0) }
	go updates.poll()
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
