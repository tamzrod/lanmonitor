//go:build windows

package main

import (
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func main() {
	runtime.LockOSThread()
	setDPIAwareness()
	initCommonControls()

	instance = call(kernel32, "GetModuleHandleW", 0)
	appIcon = call(user32, "LoadIconW", 0, uintptr(32512))
	uiScale = float64(windowDPI(0)) / 96
	clientW = px(clientWidth)
	clientH = px(clientHeight)

	windowBrush = createWindowBrush(colorWindowBk)
	editBrush = createWindowBrush(colorEditBk)
	mapBgBrush = createWindowBrush(colorMapBk)
	mapBorderBrush = createWindowBrush(colorMapBorder)
	hoverBrush = createWindowBrush(rgb(255, 255, 255))
	splitBrush = createWindowBrush(rgb(190, 190, 190))

	guiFont = createUIFont()
	fonts = append(fonts, guiFont)

	if !registerWindowClass("ModbusScannerWindow", syscall.NewCallback(windowProc), windowBrush) {
		return
	}
	style := uintptr(wsCaption | wsSysMenu | wsMinimizeBox | wsMaximizeBox | wsThickFrame | wsClipChildren)
	frame := rect{0, 0, int32(px(clientWidth)), int32(px(clientHeight))}
	call(user32, "AdjustWindowRectEx", unsafe.Pointer(&frame), style, 0, wsExControlParent)
	mainWindow = call(user32, "CreateWindowExW",
		wsExControlParent|wsExAppWindow, "ModbusScannerWindow", windowTitle(), style,
		100, 100, int(frame.Right-frame.Left), int(frame.Bottom-frame.Top),
		0, 0, instance, 0)
	if mainWindow == 0 {
		return
	}
	createControls()
	var rc rect
	call(user32, "GetClientRect", mainWindow, unsafe.Pointer(&rc))
	layoutControls(int(rc.Right), int(rc.Bottom))

	ip, err := parseCommandLine(os.Args[1:])
	if err != nil {
		showError(err.Error())
	} else if ip != "" {
		suppressChanges = true
		setText(ipEdit, ip)
		suppressChanges = false
	}

	centerWindow(mainWindow, clientWidth, clientHeight)
	call(user32, "ShowWindow", mainWindow, swShow)
	call(user32, "UpdateWindow", mainWindow)
	call(user32, "SetFocus", ipEdit)

	var m msg
	for {
		if int32(call(user32, "GetMessageW", unsafe.Pointer(&m), 0, 0, 0)) <= 0 {
			break
		}
		if call(user32, "IsDialogMessageW", mainWindow, unsafe.Pointer(&m)) != 0 {
			continue
		}
		call(user32, "TranslateMessage", unsafe.Pointer(&m))
		call(user32, "DispatchMessageW", unsafe.Pointer(&m))
	}
}
