//go:build windows

package main

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	procRegisterClassExW             = user32.NewProc("RegisterClassExW")
	procCreateWindowExW              = user32.NewProc("CreateWindowExW")
	procShowWindow                   = user32.NewProc("ShowWindow")
	procUpdateWindow                 = user32.NewProc("UpdateWindow")
	procMoveWindow                   = user32.NewProc("MoveWindow")
	procGetClientRect                = user32.NewProc("GetClientRect")
	procGetMessageW                  = user32.NewProc("GetMessageW")
	procTranslateMessage             = user32.NewProc("TranslateMessage")
	procDispatchMessageW             = user32.NewProc("DispatchMessageW")
	procPostQuitMessage              = user32.NewProc("PostQuitMessage")
	procPostMessageW                 = user32.NewProc("PostMessageW")
	procSendMessageW                 = user32.NewProc("SendMessageW")
	procDefWindowProcW               = user32.NewProc("DefWindowProcW")
	procCallWindowProcW              = user32.NewProc("CallWindowProcW")
	procSetWindowTextW               = user32.NewProc("SetWindowTextW")
	procGetWindowTextW               = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW         = user32.NewProc("GetWindowTextLengthW")
	procSetFocus                     = user32.NewProc("SetFocus")
	procEnableWindow                 = user32.NewProc("EnableWindow")
	procInvalidateRect               = user32.NewProc("InvalidateRect")
	procBeginPaint                   = user32.NewProc("BeginPaint")
	procEndPaint                     = user32.NewProc("EndPaint")
	procFillRect                     = user32.NewProc("FillRect")
	procLoadCursorW                  = user32.NewProc("LoadCursorW")
	procLoadIconW                    = user32.NewProc("LoadIconW")
	procMessageBoxW                  = user32.NewProc("MessageBoxW")
	procGetKeyState                  = user32.NewProc("GetKeyState")
	procGetDC                        = user32.NewProc("GetDC")
	procReleaseDC                    = user32.NewProc("ReleaseDC")
	procOpenClipboard                = user32.NewProc("OpenClipboard")
	procEmptyClipboard               = user32.NewProc("EmptyClipboard")
	procSetClipboardData             = user32.NewProc("SetClipboardData")
	procCloseClipboard               = user32.NewProc("CloseClipboard")
	procSetWindowLongPtrW            = user32.NewProc("SetWindowLongPtrW")
	procSetWindowLongW               = user32.NewProc("SetWindowLongW")
	procSetProcessDPIAware           = user32.NewProc("SetProcessDPIAware")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForWindow              = user32.NewProc("GetDpiForWindow")

	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procGetDeviceCaps    = gdi32.NewProc("GetDeviceCaps")

	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
	procGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")

	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")

	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsVisible          = 0x10000000
	wsChild            = 0x40000000
	wsTabStop          = 0x00010000
	wsBorder           = 0x00800000
	wsVScroll          = 0x00200000
	wsClipChildren     = 0x02000000
	wsExClientEdge     = 0x00000200

	ssLeft        = 0x00000000
	ssCenterImage = 0x00000200

	esLeft        = 0x00000000
	esMultiline   = 0x00000004
	esAutoVScroll = 0x00000040
	esAutoHScroll = 0x00000080
	esReadOnly    = 0x00000800
	esPassword    = 0x00000020
	esWantReturn  = 0x00001000

	bsPushButton    = 0x00000000
	bsDefPushButton = 0x00000001
	bsAutoCheckBox  = 0x00000003

	cbsDropDownList = 0x00000003
	lbsNotify       = 0x00000001
	lbsNoIntHeight  = 0x00000100

	wmCreate        = 0x0001
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmGetTextLength = 0x000E
	wmGetMinMaxInfo = 0x0024
	wmSetFont       = 0x0030
	wmCommand       = 0x0111
	wmCtlColorEdit  = 0x0133
	wmCtlColorList  = 0x0134
	wmCtlColorStat  = 0x0138
	wmKeyDown       = 0x0100
	wmChar          = 0x0102
	wmDpiChanged    = 0x02E0
	wmUser          = 0x0400

	wmAppAgentReply = wmUser + 2
	wmAppTestReply  = wmUser + 3

	emSetSel          = 0x00B1
	emScrollCaret     = 0x00B7
	emLimitText       = 0x00C5
	emSetPasswordChar = 0x00CC
	emSetCueBanner    = 0x1501

	lbAddString    = 0x0180
	lbResetContent = 0x0184
	lbSetCurSel    = 0x0186
	lbGetCurSel    = 0x0188
	lbnSelChange   = 1

	cbAddString    = 0x0143
	cbResetContent = 0x014B
	cbSetCurSel    = 0x014E
	cbGetCurSel    = 0x0147
	cbnSelChange   = 1

	bmGetCheck   = 0x00F0
	bmSetCheck   = 0x00F1
	bstUnchecked = 0
	bstChecked   = 1

	enChange = 0x0300

	vkReturn  = 0x0D
	vkShift   = 0x10
	vkControl = 0x11

	swHide       = 0
	swShowNormal = 1
	swShow       = 5

	cwUseDefault = 0x80000000
	gwlpWndProc  = -4

	idiApplication = 32512
	idcArrow       = 32512

	mbOK          = 0x00000000
	mbYesNo       = 0x00000004
	mbIconError   = 0x00000010
	mbIconWarning = 0x00000030
	mbIconInfo    = 0x00000040
	idYes         = 6

	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	transparentMode = 1
	opaqueMode      = 2
	fwNormal        = 400
	fwSemiBold      = 600
	fwBold          = 700
	defaultCharset  = 1
	cleartypeQual   = 5
	logPixelsY      = 90

	iccStandardClasses = 0x00004000

	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
)

// Control IDs
const (
	idNavChat = 101 + iota
	idNavProviders
	idNavAgent
	idNavStorage
	idQuickProvider
	idBtnTheme
	idBtnNewChat

	// Chat view
	idEditSearch
	idListChats
	idBtnDeleteChat
	idEditTranscript
	idEditComposer
	idBtnSend
	idBtnCopyReply

	// Providers view
	idListProviders
	idEditProvKey
	idBtnToggleKey
	idEditProvModel
	idComboModelPreset
	idEditProvURL
	idBtnSaveProv
	idBtnUseProv
	idBtnTestProv
	idBtnResetProv

	// Agent view
	idComboPreset
	idBtnApplyPreset
	idEditSystemPrompt
	idEditTemp
	idEditMaxCtx
	idChkLightweight
	idBtnSaveAgent

	// Storage view
	idBtnOpenFolder
	idBtnExportBackup
	idBtnImportBackup
	idChkExportKeys
	idBtnClearChats
)

type pointStruct struct {
	x int32
	y int32
}

type rectStruct struct {
	left   int32
	top    int32
	right  int32
	bottom int32
}

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      pointStruct
}

type minMaxInfo struct {
	ptReserved     pointStruct
	ptMaxSize      pointStruct
	ptMaxPosition  pointStruct
	ptMinTrackSize pointStruct
	ptMaxTrackSize pointStruct
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type paintStruct struct {
	hdc         uintptr
	fErase      int32
	rcPaint     rectStruct
	fRestore    int32
	fIncUpdate  int32
	rgbReserved [32]byte
}

type initCommonControlsExStruct struct {
	dwSize uint32
	dwICC  uint32
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

type themePalette struct {
	bg      uintptr
	surface uintptr
	text    uintptr
	muted   uintptr
}

type agentReplyResult struct {
	chatID   string
	provider ProviderID
	model    string
	reply    string
	err      error
}

type testReplyResult struct {
	provider ProviderID
	reply    string
	err      error
}

type appState struct {
	hwndMain  uintptr
	hInstance uintptr
	dpi       uint32

	fontUI    uintptr
	fontBold  uintptr
	fontTitle uintptr
	fontMono  uintptr

	brushWindow  uintptr
	brushSurface uintptr

	activeView       int
	selectedChatIdx  int
	selectedProvIdx  int
	filteredChatIdxs []int
	busy             bool
	testing          bool
	showAPIKey       bool

	ws WorkspaceData

	mu             sync.Mutex
	pendingReplies []agentReplyResult
	pendingTests   []testReplyResult

	origProcs map[uintptr]uintptr

	// Top bar
	btnNavChat       uintptr
	btnNavProviders  uintptr
	btnNavAgent      uintptr
	btnNavStorage    uintptr
	comboQuickProv   uintptr
	btnTheme         uintptr
	btnNewChat       uintptr

	// Chat view
	editSearch     uintptr
	listChats      uintptr
	btnDeleteChat  uintptr
	lblChatHeader  uintptr
	editTranscript uintptr
	editComposer   uintptr
	btnSend        uintptr
	btnCopyReply   uintptr
	lblStatus      uintptr

	// Providers view
	listProviders    uintptr
	lblProvTitle     uintptr
	lblProvDesc      uintptr
	lblProvKey       uintptr
	editProvKey      uintptr
	btnToggleKey     uintptr
	lblProvModel     uintptr
	editProvModel    uintptr
	lblModelPreset   uintptr
	comboModelPreset uintptr
	lblProvURL       uintptr
	editProvURL      uintptr
	btnSaveProv      uintptr
	btnUseProv       uintptr
	btnTestProv      uintptr
	btnResetProv     uintptr
	lblProvStatus    uintptr

	// Agent view
	lblPreset        uintptr
	comboPreset      uintptr
	btnApplyPreset   uintptr
	lblSystemPrompt  uintptr
	editSystemPrompt uintptr
	lblTemp          uintptr
	editTemp         uintptr
	lblMaxCtx        uintptr
	editMaxCtx       uintptr
	chkLightweight   uintptr
	btnSaveAgent     uintptr
	lblAgentStatus   uintptr

	// Storage view
	lblStorageHead  uintptr
	editStorInfo    uintptr
	btnOpenFolder   uintptr
	btnExportBackup uintptr
	btnImportBackup uintptr
	chkExportKeys   uintptr
	btnClearChats   uintptr
	lblStorageHint  uintptr
}

var (
	ui                       *appState
	cbMainWndProc            uintptr
	cbComposerSubclassProc   uintptr
	cbSelectAllSubclassProc  uintptr
)

func rgbColor(r, g, b byte) uintptr {
	return uintptr(uint32(r) | (uint32(g) << 8) | (uint32(b) << 16))
}

func currentPalette(theme string) themePalette {
	if theme == "dark" {
		return themePalette{
			bg:      rgbColor(24, 26, 31),
			surface: rgbColor(33, 36, 43),
			text:    rgbColor(235, 238, 244),
			muted:   rgbColor(162, 170, 184),
		}
	}
	return themePalette{
		bg:      rgbColor(244, 246, 250),
		surface: rgbColor(255, 255, 255),
		text:    rgbColor(24, 28, 36),
		muted:   rgbColor(98, 108, 124),
	}
}

func toUTF16(s string) []uint16 {
	clean := strings.ReplaceAll(s, "\x00", "")
	u, err := syscall.UTF16FromString(clean)
	if err != nil || len(u) == 0 {
		return []uint16{0}
	}
	return u
}

func setWindowText(hwnd uintptr, text string) {
	if hwnd == 0 {
		return
	}
	u := toUTF16(text)
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&u[0])))
}

func getWindowText(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), length+1)
	return syscall.UTF16ToString(buf)
}

func setWindowLongPtr(hwnd uintptr, index int32, newVal uintptr) uintptr {
	if procSetWindowLongPtrW.Find() == nil {
		ret, _, _ := procSetWindowLongPtrW.Call(hwnd, uintptr(int(index)), newVal)
		return ret
	}
	ret, _, _ := procSetWindowLongW.Call(hwnd, uintptr(int(index)), newVal)
	return ret
}

func enableDPIAwareness() {
	if procSetProcessDpiAwarenessContext.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
		ctx := ^uintptr(3)
		ret, _, _ := procSetProcessDpiAwarenessContext.Call(ctx)
		if ret != 0 {
			return
		}
	}
	if procSetProcessDPIAware.Find() == nil {
		procSetProcessDPIAware.Call()
	}
}

func detectWindowDPI(hwnd uintptr) uint32 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi >= 96 {
			return uint32(dpi)
		}
	}
	hdc, _, _ := procGetDC.Call(hwnd)
	if hdc != 0 {
		dpi, _, _ := procGetDeviceCaps.Call(hdc, logPixelsY)
		procReleaseDC.Call(hwnd, hdc)
		if dpi >= 96 {
			return uint32(dpi)
		}
	}
	return 96
}

func (a *appState) scale(px int32) int32 {
	if a.dpi == 0 {
		return px
	}
	return (px*int32(a.dpi) + 48) / 96
}

func (a *appState) createFonts() {
	a.destroyFonts()
	faceUI := toUTF16("Segoe UI")
	faceMono := toUTF16("Consolas")

	negHeight := func(pt int32) uintptr {
		h := -((pt * int32(a.dpi)) / 72)
		if h == 0 {
			h = -12
		}
		return uintptr(int(h))
	}

	a.fontUI, _, _ = procCreateFontW.Call(
		negHeight(9), 0, 0, 0, fwNormal, 0, 0, 0, defaultCharset, 0, 0, cleartypeQual, 0,
		uintptr(unsafe.Pointer(&faceUI[0])),
	)
	a.fontBold, _, _ = procCreateFontW.Call(
		negHeight(9), 0, 0, 0, fwSemiBold, 0, 0, 0, defaultCharset, 0, 0, cleartypeQual, 0,
		uintptr(unsafe.Pointer(&faceUI[0])),
	)
	a.fontTitle, _, _ = procCreateFontW.Call(
		negHeight(11), 0, 0, 0, fwBold, 0, 0, 0, defaultCharset, 0, 0, cleartypeQual, 0,
		uintptr(unsafe.Pointer(&faceUI[0])),
	)
	a.fontMono, _, _ = procCreateFontW.Call(
		negHeight(9), 0, 0, 0, fwNormal, 0, 0, 0, defaultCharset, 0, 0, cleartypeQual, 0,
		uintptr(unsafe.Pointer(&faceMono[0])),
	)
	runtime.KeepAlive(faceUI)
	runtime.KeepAlive(faceMono)
}

func (a *appState) destroyFonts() {
	for _, f := range []*uintptr{&a.fontUI, &a.fontBold, &a.fontTitle, &a.fontMono} {
		if *f != 0 {
			procDeleteObject.Call(*f)
			*f = 0
		}
	}
}

func (a *appState) rebuildBrushes() {
	if a.brushWindow != 0 {
		procDeleteObject.Call(a.brushWindow)
		a.brushWindow = 0
	}
	if a.brushSurface != 0 {
		procDeleteObject.Call(a.brushSurface)
		a.brushSurface = 0
	}
	pal := currentPalette(a.ws.Settings.Theme)
	a.brushWindow, _, _ = procCreateSolidBrush.Call(pal.bg)
	a.brushSurface, _, _ = procCreateSolidBrush.Call(pal.surface)
}

func (a *appState) createChild(className, text string, style, exStyle uint32, id uintptr) uintptr {
	uClass := toUTF16(className)
	uText := toUTF16(text)
	hwnd, _, _ := procCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(&uClass[0])),
		uintptr(unsafe.Pointer(&uText[0])),
		uintptr(wsChild|style),
		0, 0, 10, 10,
		a.hwndMain,
		id,
		a.hInstance,
		0,
	)
	runtime.KeepAlive(uClass)
	runtime.KeepAlive(uText)
	if hwnd != 0 && a.fontUI != 0 {
		procSendMessageW.Call(hwnd, wmSetFont, a.fontUI, 1)
	}
	return hwnd
}

func (a *appState) subclass(hwnd uintptr, proc uintptr) {
	if hwnd == 0 {
		return
	}
	orig := setWindowLongPtr(hwnd, gwlpWndProc, proc)
	if orig != 0 {
		a.origProcs[hwnd] = orig
	}
}

func setCueBanner(hwnd uintptr, text string) {
	if hwnd == 0 {
		return
	}
	u := toUTF16(text)
	procSendMessageW.Call(hwnd, emSetCueBanner, 1, uintptr(unsafe.Pointer(&u[0])))
}

func setEditLimit(hwnd uintptr, maxBytes uintptr) {
	if hwnd != 0 {
		procSendMessageW.Call(hwnd, emLimitText, maxBytes, 0)
	}
}

func scrollEditToBottom(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	n, _, _ := procSendMessageW.Call(hwnd, wmGetTextLength, 0, 0)
	procSendMessageW.Call(hwnd, emSetSel, n, n)
	procSendMessageW.Call(hwnd, emScrollCaret, 0, 0)
}

func showMessage(hwnd uintptr, title, msg string, flags uint32) uintptr {
	uTitle := toUTF16(title)
	uMsg := toUTF16(msg)
	ret, _, _ := procMessageBoxW.Call(
		hwnd,
		uintptr(unsafe.Pointer(&uMsg[0])),
		uintptr(unsafe.Pointer(&uTitle[0])),
		uintptr(flags),
	)
	runtime.KeepAlive(uTitle)
	runtime.KeepAlive(uMsg)
	return ret
}

func copyTextToClipboard(hwnd uintptr, text string) bool {
	if text == "" {
		return false
	}
	u16 := toUTF16(NormalizeNewlines(text))
	byteLen := uintptr(len(u16) * 2)

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return false
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), byteLen)
	runtime.KeepAlive(u16)
	procGlobalUnlock.Call(hMem)

	opened, _, _ := procOpenClipboard.Call(hwnd)
	if opened == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	procEmptyClipboard.Call()
	res, _, _ := procSetClipboardData.Call(cfUnicodeText, hMem)
	procCloseClipboard.Call()
	if res == 0 {
		procGlobalFree.Call(hMem)
		return false
	}
	return true
}

func openBackupDialog(hwnd uintptr) (string, bool) {
	fileBuf := make([]uint16, 4096)
	filter := []uint16{'R', 'e', 's', 'p', 'a', 'l', 'd', 'o', ' ', 'J', 'S', 'O', 'N', 0, '*', '.', 'j', 's', 'o', 'n', 0, 'T', 'o', 'd', 'o', 's', 0, '*', '.', '*', 0, 0}
	title := toUTF16("Importar respaldo JSON de Kite Agent")
	defExt := toUTF16("json")

	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.hwndOwner = hwnd
	ofn.lpstrFilter = &filter[0]
	ofn.nFilterIndex = 1
	ofn.lpstrFile = &fileBuf[0]
	ofn.nMaxFile = uint32(len(fileBuf))
	ofn.lpstrTitle = &title[0]
	ofn.lpstrDefExt = &defExt[0]
	ofn.flags = ofnFileMustExist | ofnPathMustExist | ofnNoChangeDir

	ok, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(fileBuf)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	runtime.KeepAlive(defExt)
	if ok == 0 {
		return "", false
	}
	return syscall.UTF16ToString(fileBuf), true
}

func saveBackupDialog(hwnd uintptr) (string, bool) {
	fileBuf := make([]uint16, 4096)
	initial := toUTF16("kite-agent-respaldo.json")
	copy(fileBuf, initial)

	filter := []uint16{'R', 'e', 's', 'p', 'a', 'l', 'd', 'o', ' ', 'J', 'S', 'O', 'N', 0, '*', '.', 'j', 's', 'o', 'n', 0, 0}
	title := toUTF16("Exportar respaldo JSON de Kite Agent")
	defExt := toUTF16("json")

	var ofn openFileNameW
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	ofn.hwndOwner = hwnd
	ofn.lpstrFilter = &filter[0]
	ofn.nFilterIndex = 1
	ofn.lpstrFile = &fileBuf[0]
	ofn.nMaxFile = uint32(len(fileBuf))
	ofn.lpstrTitle = &title[0]
	ofn.lpstrDefExt = &defExt[0]
	ofn.flags = ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir

	ok, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(fileBuf)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(title)
	runtime.KeepAlive(defExt)
	if ok == 0 {
		return "", false
	}
	return syscall.UTF16ToString(fileBuf), true
}

func (a *appState) initControls() {
	// Top bar
	a.btnNavChat = a.createChild("BUTTON", "Chat", bsPushButton|wsTabStop, 0, idNavChat)
	a.btnNavProviders = a.createChild("BUTTON", "Proveedores / API Keys", bsPushButton|wsTabStop, 0, idNavProviders)
	a.btnNavAgent = a.createChild("BUTTON", "Agente", bsPushButton|wsTabStop, 0, idNavAgent)
	a.btnNavStorage = a.createChild("BUTTON", "Zero-Install", bsPushButton|wsTabStop, 0, idNavStorage)
	a.comboQuickProv = a.createChild("COMBOBOX", "", cbsDropDownList|wsVScroll|wsTabStop, 0, idQuickProvider)
	a.btnTheme = a.createChild("BUTTON", "Tema Oscuro", bsPushButton|wsTabStop, 0, idBtnTheme)
	a.btnNewChat = a.createChild("BUTTON", "+ Nuevo Chat", bsPushButton|wsTabStop, 0, idBtnNewChat)

	// Chat view
	a.editSearch = a.createChild("EDIT", "", esLeft|esAutoHScroll|wsTabStop, wsExClientEdge, idEditSearch)
	setCueBanner(a.editSearch, "Buscar en historial...")
	a.listChats = a.createChild("LISTBOX", "", lbsNotify|lbsNoIntHeight|wsVScroll|wsTabStop, wsExClientEdge, idListChats)
	a.btnDeleteChat = a.createChild("BUTTON", "Eliminar Chat", bsPushButton|wsTabStop, 0, idBtnDeleteChat)

	a.lblChatHeader = a.createChild("STATIC", "", ssLeft|ssCenterImage, 0, 0)
	a.editTranscript = a.createChild("EDIT", "", esLeft|esMultiline|esAutoVScroll|esReadOnly|wsVScroll|wsTabStop, wsExClientEdge, idEditTranscript)
	setEditLimit(a.editTranscript, 4*1024*1024)
	a.editComposer = a.createChild("EDIT", "", esLeft|esMultiline|esAutoVScroll|esWantReturn|wsVScroll|wsTabStop, wsExClientEdge, idEditComposer)
	setEditLimit(a.editComposer, 512*1024)
	a.btnSend = a.createChild("BUTTON", "Enviar", bsDefPushButton|wsTabStop, 0, idBtnSend)
	a.btnCopyReply = a.createChild("BUTTON", "Copiar Resp.", bsPushButton|wsTabStop, 0, idBtnCopyReply)
	a.lblStatus = a.createChild("STATIC", "Listo.", ssLeft|ssCenterImage, 0, 0)

	// Providers view
	a.listProviders = a.createChild("LISTBOX", "", lbsNotify|lbsNoIntHeight|wsVScroll|wsTabStop, wsExClientEdge, idListProviders)
	a.lblProvTitle = a.createChild("STATIC", "", ssLeft|ssCenterImage, 0, 0)
	a.lblProvDesc = a.createChild("STATIC", "", ssLeft, 0, 0)
	a.lblProvKey = a.createChild("STATIC", "API Key (guardada localmente en settings.json):", ssLeft|ssCenterImage, 0, 0)
	a.editProvKey = a.createChild("EDIT", "", esLeft|esAutoHScroll|esPassword|wsTabStop, wsExClientEdge, idEditProvKey)
	a.btnToggleKey = a.createChild("BUTTON", "Mostrar", bsPushButton|wsTabStop, 0, idBtnToggleKey)
	a.lblProvModel = a.createChild("STATIC", "Modelo activo:", ssLeft|ssCenterImage, 0, 0)
	a.editProvModel = a.createChild("EDIT", "", esLeft|esAutoHScroll|wsTabStop, wsExClientEdge, idEditProvModel)
	a.lblModelPreset = a.createChild("STATIC", "Modelos sugeridos:", ssLeft|ssCenterImage, 0, 0)
	a.comboModelPreset = a.createChild("COMBOBOX", "", cbsDropDownList|wsVScroll|wsTabStop, 0, idComboModelPreset)
	a.lblProvURL = a.createChild("STATIC", "URL base de la API:", ssLeft|ssCenterImage, 0, 0)
	a.editProvURL = a.createChild("EDIT", "", esLeft|esAutoHScroll|wsTabStop, wsExClientEdge, idEditProvURL)
	a.btnSaveProv = a.createChild("BUTTON", "Guardar Proveedor", bsDefPushButton|wsTabStop, 0, idBtnSaveProv)
	a.btnUseProv = a.createChild("BUTTON", "Usar como Activo", bsPushButton|wsTabStop, 0, idBtnUseProv)
	a.btnTestProv = a.createChild("BUTTON", "Probar Conexión", bsPushButton|wsTabStop, 0, idBtnTestProv)
	a.btnResetProv = a.createChild("BUTTON", "Restablecer Valores", bsPushButton|wsTabStop, 0, idBtnResetProv)
	a.lblProvStatus = a.createChild("STATIC", "", ssLeft, 0, 0)

	// Agent view
	a.lblPreset = a.createChild("STATIC", "Plantilla de comportamiento del agente:", ssLeft|ssCenterImage, 0, 0)
	a.comboPreset = a.createChild("COMBOBOX", "", cbsDropDownList|wsVScroll|wsTabStop, 0, idComboPreset)
	a.btnApplyPreset = a.createChild("BUTTON", "Aplicar Plantilla", bsPushButton|wsTabStop, 0, idBtnApplyPreset)
	a.lblSystemPrompt = a.createChild("STATIC", "System Prompt (instrucciones permanentes para el modelo):", ssLeft|ssCenterImage, 0, 0)
	a.editSystemPrompt = a.createChild("EDIT", "", esLeft|esMultiline|esAutoVScroll|esWantReturn|wsVScroll|wsTabStop, wsExClientEdge, idEditSystemPrompt)
	setEditLimit(a.editSystemPrompt, 256*1024)
	a.lblTemp = a.createChild("STATIC", "Temperatura (0.0 a 2.0):", ssLeft|ssCenterImage, 0, 0)
	a.editTemp = a.createChild("EDIT", "", esLeft|esAutoHScroll|wsTabStop, wsExClientEdge, idEditTemp)
	a.lblMaxCtx = a.createChild("STATIC", "Mensajes de contexto (1 a 100):", ssLeft|ssCenterImage, 0, 0)
	a.editMaxCtx = a.createChild("EDIT", "", esLeft|esAutoHScroll|wsTabStop, wsExClientEdge, idEditMaxCtx)
	a.chkLightweight = a.createChild("BUTTON", "Modo Ultra Ligero (limita el historial visible a 40 mensajes para PCs antiguos)", bsAutoCheckBox|wsTabStop, 0, idChkLightweight)
	a.btnSaveAgent = a.createChild("BUTTON", "Guardar Configuración del Agente", bsDefPushButton|wsTabStop, 0, idBtnSaveAgent)
	a.lblAgentStatus = a.createChild("STATIC", "", ssLeft|ssCenterImage, 0, 0)

	// Storage view
	a.lblStorageHead = a.createChild("STATIC", "Almacenamiento Portable Zero-Install y Respaldo", ssLeft|ssCenterImage, 0, 0)
	a.editStorInfo = a.createChild("EDIT", "", esLeft|esMultiline|esAutoVScroll|esReadOnly|wsVScroll|wsTabStop, wsExClientEdge, 0)
	a.btnOpenFolder = a.createChild("BUTTON", "Abrir Carpeta de Datos", bsPushButton|wsTabStop, 0, idBtnOpenFolder)
	a.btnExportBackup = a.createChild("BUTTON", "Exportar Respaldo JSON...", bsPushButton|wsTabStop, 0, idBtnExportBackup)
	a.btnImportBackup = a.createChild("BUTTON", "Importar Respaldo JSON...", bsPushButton|wsTabStop, 0, idBtnImportBackup)
	a.chkExportKeys = a.createChild("BUTTON", "Incluir API keys al exportar respaldo (desactivado por seguridad)", bsAutoCheckBox|wsTabStop, 0, idChkExportKeys)
	a.btnClearChats = a.createChild("BUTTON", "Borrar Todo el Historial", bsPushButton|wsTabStop, 0, idBtnClearChats)
	a.lblStorageHint = a.createChild("STATIC", "Todos los datos viven en formato JSON compacto en tu máquina, sin nube ni telemetría.", ssLeft, 0, 0)

	// Subclass edits for Enter/Shift+Enter/Ctrl+A
	a.subclass(a.editComposer, cbComposerSubclassProc)
	a.subclass(a.editTranscript, cbSelectAllSubclassProc)
	a.subclass(a.editSystemPrompt, cbSelectAllSubclassProc)
	a.subclass(a.editStorInfo, cbSelectAllSubclassProc)

	// Populate quick provider combo & agent presets combo
	for _, p := range AllProviders() {
		u := toUTF16(p.Name)
		procSendMessageW.Call(a.comboQuickProv, cbAddString, 0, uintptr(unsafe.Pointer(&u[0])))
	}
	for _, pr := range AgentPresets {
		u := toUTF16(pr.Name)
		procSendMessageW.Call(a.comboPreset, cbAddString, 0, uintptr(unsafe.Pointer(&u[0])))
	}
	procSendMessageW.Call(a.comboPreset, cbSetCurSel, 0, 0)

	a.applyFontsToControls()
	a.syncProviderControlsToSelected()
	a.syncAgentControls()
	a.refreshProviderList()
	a.refreshChatList()
	a.refreshActiveChatView()
	a.refreshStorageInfo()
	a.refreshTopBar()
	a.switchView(0)
}

func (a *appState) applyFontsToControls() {
	allUI := []uintptr{
		a.btnNavChat, a.btnNavProviders, a.btnNavAgent, a.btnNavStorage,
		a.comboQuickProv, a.btnTheme, a.btnNewChat,
		a.editSearch, a.listChats, a.btnDeleteChat,
		a.editTranscript, a.editComposer, a.btnSend, a.btnCopyReply, a.lblStatus,
		a.listProviders, a.lblProvDesc, a.lblProvKey, a.editProvKey, a.btnToggleKey,
		a.lblProvModel, a.editProvModel, a.lblModelPreset, a.comboModelPreset,
		a.lblProvURL, a.editProvURL, a.btnSaveProv, a.btnUseProv, a.btnTestProv, a.btnResetProv, a.lblProvStatus,
		a.lblPreset, a.comboPreset, a.btnApplyPreset, a.lblSystemPrompt, a.editSystemPrompt,
		a.lblTemp, a.editTemp, a.lblMaxCtx, a.editMaxCtx, a.chkLightweight, a.btnSaveAgent, a.lblAgentStatus,
		a.btnOpenFolder, a.btnExportBackup, a.btnImportBackup, a.chkExportKeys, a.btnClearChats, a.lblStorageHint,
	}
	for _, h := range allUI {
		if h != 0 {
			procSendMessageW.Call(h, wmSetFont, a.fontUI, 1)
		}
	}
	for _, h := range []uintptr{a.lblChatHeader, a.lblProvTitle, a.lblStorageHead} {
		if h != 0 {
			procSendMessageW.Call(h, wmSetFont, a.fontTitle, 1)
		}
	}
	if a.editStorInfo != 0 {
		procSendMessageW.Call(a.editStorInfo, wmSetFont, a.fontMono, 1)
	}
	a.updateNavButtonWeights()
}

func (a *appState) updateNavButtonWeights() {
	tabs := []uintptr{a.btnNavChat, a.btnNavProviders, a.btnNavAgent, a.btnNavStorage}
	for i, h := range tabs {
		if h == 0 {
			continue
		}
		f := a.fontUI
		if i == a.activeView {
			f = a.fontBold
		}
		procSendMessageW.Call(h, wmSetFont, f, 1)
	}
}

func showHwnd(hwnd uintptr, visible bool) {
	if hwnd == 0 {
		return
	}
	if visible {
		procShowWindow.Call(hwnd, swShow)
	} else {
		procShowWindow.Call(hwnd, swHide)
	}
}

func moveHwnd(hwnd uintptr, x, y, w, h int32) {
	if hwnd == 0 {
		return
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	procMoveWindow.Call(hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
}

func (a *appState) switchView(view int) {
	a.activeView = view
	a.updateNavButtonWeights()

	chatCtrls := []uintptr{
		a.editSearch, a.listChats, a.btnDeleteChat, a.lblChatHeader,
		a.editTranscript, a.editComposer, a.btnSend, a.btnCopyReply, a.lblStatus,
	}
	provCtrls := []uintptr{
		a.listProviders, a.lblProvTitle, a.lblProvDesc, a.lblProvKey, a.editProvKey,
		a.btnToggleKey, a.lblProvModel, a.editProvModel, a.lblModelPreset, a.comboModelPreset,
		a.lblProvURL, a.editProvURL, a.btnSaveProv, a.btnUseProv, a.btnTestProv,
		a.btnResetProv, a.lblProvStatus,
	}
	agentCtrls := []uintptr{
		a.lblPreset, a.comboPreset, a.btnApplyPreset, a.lblSystemPrompt, a.editSystemPrompt,
		a.lblTemp, a.editTemp, a.lblMaxCtx, a.editMaxCtx, a.chkLightweight,
		a.btnSaveAgent, a.lblAgentStatus,
	}
	storCtrls := []uintptr{
		a.lblStorageHead, a.editStorInfo, a.btnOpenFolder, a.btnExportBackup,
		a.btnImportBackup, a.chkExportKeys, a.btnClearChats, a.lblStorageHint,
	}

	for _, h := range chatCtrls {
		showHwnd(h, view == 0)
	}
	for _, h := range provCtrls {
		showHwnd(h, view == 1)
	}
	for _, h := range agentCtrls {
		showHwnd(h, view == 2)
	}
	for _, h := range storCtrls {
		showHwnd(h, view == 3)
	}

	if view == 3 {
		a.refreshStorageInfo()
	}
	a.layoutControls()
	procInvalidateRect.Call(a.hwndMain, 0, 1)
}

func (a *appState) layoutControls() {
	if a.hwndMain == 0 {
		return
	}
	var rc rectStruct
	procGetClientRect.Call(a.hwndMain, uintptr(unsafe.Pointer(&rc)))
	w := rc.right - rc.left
	h := rc.bottom - rc.top
	if w < 100 || h < 100 {
		return
	}

	s := a.scale
	pad := s(12)
	gap := s(8)
	topH := s(30)

	// Top bar
	x := pad
	y := pad
	moveHwnd(a.btnNavChat, x, y, s(74), topH)
	x += s(74) + gap
	moveHwnd(a.btnNavProviders, x, y, s(168), topH)
	x += s(168) + gap
	moveHwnd(a.btnNavAgent, x, y, s(78), topH)
	x += s(78) + gap
	moveHwnd(a.btnNavStorage, x, y, s(96), topH)

	newW := s(112)
	themeW := s(106)
	comboW := s(205)
	rightX := w - pad - newW
	moveHwnd(a.btnNewChat, rightX, y, newW, topH)
	rightX -= gap + themeW
	moveHwnd(a.btnTheme, rightX, y, themeW, topH)
	comboX := rightX - gap - comboW
	if comboX > x+s(96)+gap {
		moveHwnd(a.comboQuickProv, comboX, y+s(2), comboW, s(220))
	} else {
		moveHwnd(a.comboQuickProv, rightX-gap-s(120), y+s(2), s(120), s(220))
	}

	contentY := pad + topH + pad
	contentH := h - contentY - pad
	if contentH < s(180) {
		contentH = s(180)
	}

	switch a.activeView {
	case 0:
		sideW := s(245)
		searchH := s(26)
		delH := s(30)
		listH := contentH - searchH - delH - gap*2
		if listH < s(60) {
			listH = s(60)
		}
		moveHwnd(a.editSearch, pad, contentY, sideW, searchH)
		moveHwnd(a.listChats, pad, contentY+searchH+gap, sideW, listH)
		moveHwnd(a.btnDeleteChat, pad, contentY+searchH+gap+listH+gap, sideW, delH)

		mainX := pad + sideW + pad
		mainW := w - mainX - pad
		if mainW < s(240) {
			mainW = s(240)
		}
		headH := s(26)
		statusH := s(22)
		compH := s(74)
		btnSideW := s(108)
		transH := contentH - headH - compH - statusH - gap*3
		if transH < s(80) {
			transH = s(80)
		}

		moveHwnd(a.lblChatHeader, mainX, contentY, mainW, headH)
		moveHwnd(a.editTranscript, mainX, contentY+headH+gap, mainW, transH)

		compY := contentY + headH + gap + transH + gap
		moveHwnd(a.editComposer, mainX, compY, mainW-btnSideW-gap, compH)
		btnX := mainX + mainW - btnSideW
		moveHwnd(a.btnSend, btnX, compY, btnSideW, s(38))
		moveHwnd(a.btnCopyReply, btnX, compY+s(42), btnSideW, s(32))
		moveHwnd(a.lblStatus, mainX, compY+compH+gap, mainW, statusH)

	case 1:
		sideW := s(245)
		moveHwnd(a.listProviders, pad, contentY, sideW, contentH)

		mainX := pad + sideW + pad
		mainW := w - mainX - pad
		rowY := contentY
		moveHwnd(a.lblProvTitle, mainX, rowY, mainW, s(26))
		rowY += s(28)
		moveHwnd(a.lblProvDesc, mainX, rowY, mainW, s(22))
		rowY += s(30)

		moveHwnd(a.lblProvKey, mainX, rowY, mainW, s(22))
		rowY += s(24)
		showBtnW := s(88)
		moveHwnd(a.editProvKey, mainX, rowY, mainW-showBtnW-gap, s(28))
		moveHwnd(a.btnToggleKey, mainX+mainW-showBtnW, rowY, showBtnW, s(28))
		rowY += s(38)

		halfW := (mainW - gap) / 2
		moveHwnd(a.lblProvModel, mainX, rowY, halfW, s(22))
		moveHwnd(a.lblModelPreset, mainX+halfW+gap, rowY, mainW-halfW-gap, s(22))
		rowY += s(24)
		moveHwnd(a.editProvModel, mainX, rowY, halfW, s(28))
		moveHwnd(a.comboModelPreset, mainX+halfW+gap, rowY, mainW-halfW-gap, s(180))
		rowY += s(38)

		moveHwnd(a.lblProvURL, mainX, rowY, mainW, s(22))
		rowY += s(24)
		moveHwnd(a.editProvURL, mainX, rowY, mainW, s(28))
		rowY += s(40)

		bx := mainX
		bw := s(140)
		moveHwnd(a.btnSaveProv, bx, rowY, bw, s(32))
		bx += bw + gap
		moveHwnd(a.btnUseProv, bx, rowY, s(134), s(32))
		bx += s(134) + gap
		moveHwnd(a.btnTestProv, bx, rowY, s(130), s(32))
		bx += s(130) + gap
		moveHwnd(a.btnResetProv, bx, rowY, s(142), s(32))
		rowY += s(44)

		moveHwnd(a.lblProvStatus, mainX, rowY, mainW, s(56))

	case 2:
		mainW := w - pad*2
		rowY := contentY
		moveHwnd(a.lblPreset, pad, rowY, mainW, s(22))
		rowY += s(24)
		applyW := s(140)
		moveHwnd(a.comboPreset, pad, rowY, mainW-applyW-gap, s(180))
		moveHwnd(a.btnApplyPreset, pad+mainW-applyW, rowY, applyW, s(28))
		rowY += s(38)

		moveHwnd(a.lblSystemPrompt, pad, rowY, mainW, s(22))
		rowY += s(24)
		promptH := contentH - (rowY - contentY) - s(165)
		if promptH < s(90) {
			promptH = s(90)
		}
		moveHwnd(a.editSystemPrompt, pad, rowY, mainW, promptH)
		rowY += promptH + pad

		colW := s(220)
		moveHwnd(a.lblTemp, pad, rowY, colW, s(22))
		moveHwnd(a.lblMaxCtx, pad+colW+pad, rowY, colW, s(22))
		rowY += s(24)
		moveHwnd(a.editTemp, pad, rowY, colW, s(28))
		moveHwnd(a.editMaxCtx, pad+colW+pad, rowY, colW, s(28))
		rowY += s(38)

		moveHwnd(a.chkLightweight, pad, rowY, mainW, s(26))
		rowY += s(34)

		saveW := s(240)
		moveHwnd(a.btnSaveAgent, pad, rowY, saveW, s(32))
		moveHwnd(a.lblAgentStatus, pad+saveW+pad, rowY, mainW-saveW-pad, s(32))

	case 3:
		mainW := w - pad*2
		rowY := contentY
		moveHwnd(a.lblStorageHead, pad, rowY, mainW, s(26))
		rowY += s(32)

		infoH := contentH - s(170)
		if infoH < s(120) {
			infoH = s(120)
		}
		moveHwnd(a.editStorInfo, pad, rowY, mainW, infoH)
		rowY += infoH + pad

		moveHwnd(a.chkExportKeys, pad, rowY, mainW, s(24))
		rowY += s(32)

		bx := pad
		moveHwnd(a.btnOpenFolder, bx, rowY, s(178), s(32))
		bx += s(178) + gap
		moveHwnd(a.btnExportBackup, bx, rowY, s(195), s(32))
		bx += s(195) + gap
		moveHwnd(a.btnImportBackup, bx, rowY, s(195), s(32))
		bx += s(195) + gap
		moveHwnd(a.btnClearChats, bx, rowY, s(185), s(32))
		rowY += s(42)

		moveHwnd(a.lblStorageHint, pad, rowY, mainW, s(36))
	}
}

func (a *appState) refreshTopBar() {
	providers := AllProviders()
	activeIdx := 0
	for i, p := range providers {
		if p.ID == a.ws.Settings.ActiveProvider {
			activeIdx = i
			break
		}
	}
	procSendMessageW.Call(a.comboQuickProv, cbSetCurSel, uintptr(activeIdx), 0)

	if a.ws.Settings.Theme == "dark" {
		setWindowText(a.btnTheme, "Tema Claro")
	} else {
		setWindowText(a.btnTheme, "Tema Oscuro")
	}
}

func (a *appState) refreshChatList() {
	query := getWindowText(a.editSearch)
	a.filteredChatIdxs = FilterChatIndices(a.ws.Chats, query)

	procSendMessageW.Call(a.listChats, lbResetContent, 0, 0)
	selectedPos := -1
	for pos, chatIdx := range a.filteredChatIdxs {
		chat := a.ws.Chats[chatIdx]
		label := fmt.Sprintf("%s (%d)", chat.Title, len(chat.Messages))
		u := toUTF16(label)
		procSendMessageW.Call(a.listChats, lbAddString, 0, uintptr(unsafe.Pointer(&u[0])))
		if chatIdx == a.selectedChatIdx {
			selectedPos = pos
		}
	}
	if selectedPos >= 0 {
		procSendMessageW.Call(a.listChats, lbSetCurSel, uintptr(selectedPos), 0)
	}
}

func (a *appState) currentChat() *ChatSession {
	if a.selectedChatIdx < 0 || a.selectedChatIdx >= len(a.ws.Chats) {
		return nil
	}
	return &a.ws.Chats[a.selectedChatIdx]
}

func (a *appState) refreshActiveChatView() {
	chat := a.currentChat()
	activeMeta := GetProviderMeta(a.ws.Settings.ActiveProvider)
	activeCfg := a.ws.Settings.Providers[a.ws.Settings.ActiveProvider]
	model := strings.TrimSpace(activeCfg.Model)
	if model == "" {
		model = activeMeta.DefaultModel
	}

	if chat == nil {
		setWindowText(a.lblChatHeader, fmt.Sprintf("Sin chat seleccionado | %s (%s)", activeMeta.Name, model))
		setWindowText(a.editTranscript, FormatConversationText(nil, a.ws.Settings.LightweightMode))
		return
	}

	setWindowText(a.lblChatHeader, fmt.Sprintf("%s  |  %s  ·  %s", chat.Title, activeMeta.Name, model))
	setWindowText(a.editTranscript, FormatConversationText(chat, a.ws.Settings.LightweightMode))
	scrollEditToBottom(a.editTranscript)
}

func (a *appState) refreshProviderList() {
	procSendMessageW.Call(a.listProviders, lbResetContent, 0, 0)
	providers := AllProviders()
	for _, p := range providers {
		cfg := a.ws.Settings.Providers[p.ID]
		tag := "Sin key"
		if !p.RequiresKey {
			tag = "Local"
		} else if strings.TrimSpace(cfg.APIKey) != "" {
			tag = "Configurado"
		}
		activeMark := ""
		if p.ID == a.ws.Settings.ActiveProvider {
			activeMark = "* "
		}
		label := fmt.Sprintf("%s%s [%s]", activeMark, p.Name, tag)
		u := toUTF16(label)
		procSendMessageW.Call(a.listProviders, lbAddString, 0, uintptr(unsafe.Pointer(&u[0])))
	}
	procSendMessageW.Call(a.listProviders, lbSetCurSel, uintptr(a.selectedProvIdx), 0)
}

func (a *appState) syncProviderControlsToSelected() {
	providers := AllProviders()
	if a.selectedProvIdx < 0 || a.selectedProvIdx >= len(providers) {
		a.selectedProvIdx = 0
	}
	meta := providers[a.selectedProvIdx]
	cfg := a.ws.Settings.Providers[meta.ID]

	setWindowText(a.lblProvTitle, meta.Name)
	setWindowText(a.lblProvDesc, meta.Description)
	setWindowText(a.editProvKey, cfg.APIKey)
	setCueBanner(a.editProvKey, meta.KeyPlaceholder)
	setWindowText(a.editProvModel, cfg.Model)
	setWindowText(a.editProvURL, cfg.BaseURL)

	procSendMessageW.Call(a.comboModelPreset, cbResetContent, 0, 0)
	selectedModelIdx := -1
	for i, m := range meta.Models {
		u := toUTF16(m)
		procSendMessageW.Call(a.comboModelPreset, cbAddString, 0, uintptr(unsafe.Pointer(&u[0])))
		if m == cfg.Model {
			selectedModelIdx = i
		}
	}
	if selectedModelIdx >= 0 {
		procSendMessageW.Call(a.comboModelPreset, cbSetCurSel, uintptr(selectedModelIdx), 0)
	}
}

func (a *appState) syncAgentControls() {
	setWindowText(a.editSystemPrompt, NormalizeNewlines(a.ws.Settings.SystemPrompt))
	setWindowText(a.editTemp, strconv.FormatFloat(a.ws.Settings.Temperature, 'f', 2, 64))
	setWindowText(a.editMaxCtx, strconv.Itoa(a.ws.Settings.MaxContextMessages))
	if a.ws.Settings.LightweightMode {
		procSendMessageW.Call(a.chkLightweight, bmSetCheck, bstChecked, 0)
	} else {
		procSendMessageW.Call(a.chkLightweight, bmSetCheck, bstUnchecked, 0)
	}
}

func (a *appState) refreshStorageInfo() {
	totalMsgs := 0
	for _, c := range a.ws.Chats {
		totalMsgs += len(c.Messages)
	}
	chatsSize := fileByteSize(a.ws.Paths.ChatsFile)
	settingsSize := fileByteSize(a.ws.Paths.SettingsFile)

	modeStr := "Portable junto al ejecutable (./kite-data/)"
	if !a.ws.Paths.IsPortable {
		modeStr = "Carpeta de usuario (%LOCALAPPDATA% - ruta del .exe sin permiso de escritura)"
	}

	configured := 0
	for _, p := range AllProviders() {
		if strings.TrimSpace(a.ws.Settings.Providers[p.ID].APIKey) != "" {
			configured++
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Motor de App:       Go puro (CGO_ENABLED=0) + Win32 API Nativa\r\n")
	fmt.Fprintf(&b, "WebView / Chromium: Ninguno (0 MB extra, 0 procesos en segundo plano)\r\n")
	fmt.Fprintf(&b, "Modo Zero-Install:  %s\r\n", modeStr)
	fmt.Fprintf(&b, "Carpeta de datos:   %s\r\n", a.ws.Paths.DataDir)
	fmt.Fprintf(&b, "Archivo de chats:   %s (%s)\r\n", a.ws.Paths.ChatsFile, FormatBytes(chatsSize))
	fmt.Fprintf(&b, "Archivo de ajustes: %s (%s)\r\n", a.ws.Paths.SettingsFile, FormatBytes(settingsSize))
	fmt.Fprintf(&b, "Conversaciones:     %d chats (%d mensajes totales)\r\n", len(a.ws.Chats), totalMsgs)
	fmt.Fprintf(&b, "Proveedores c/Key:  %d configurados\r\n", configured)
	setWindowText(a.editStorInfo, b.String())
}

func (a *appState) setBusy(busy bool) {
	a.busy = busy
	enable := uintptr(1)
	if busy {
		enable = 0
	}
	procEnableWindow.Call(a.btnSend, enable)
	procEnableWindow.Call(a.btnNewChat, enable)
	procEnableWindow.Call(a.btnDeleteChat, enable)
	procEnableWindow.Call(a.comboQuickProv, enable)
}

func (a *appState) createNewChat() {
	if a.busy {
		return
	}
	activeID := a.ws.Settings.ActiveProvider
	model := a.ws.Settings.Providers[activeID].Model
	chat := CreateNewChat(activeID, model)
	a.ws.Chats = append([]ChatSession{chat}, a.ws.Chats...)
	a.selectedChatIdx = 0
	if _, err := SaveChats(a.ws.Paths, a.ws.Chats); err != nil {
		setWindowText(a.lblStatus, "Aviso: "+err.Error())
	} else {
		setWindowText(a.lblStatus, "Nuevo chat creado y guardado.")
	}
	a.refreshChatList()
	a.refreshActiveChatView()
	a.switchView(0)
	procSetFocus.Call(a.editComposer)
}

func (a *appState) deleteSelectedChat() {
	if a.busy || len(a.ws.Chats) == 0 {
		return
	}
	chat := a.currentChat()
	if chat == nil {
		return
	}
	res := showMessage(a.hwndMain, "Kite Agent", fmt.Sprintf("¿Eliminar la conversación \"%s\"?", chat.Title), mbYesNo|mbIconWarning)
	if res != idYes {
		return
	}
	a.ws.Chats = append(a.ws.Chats[:a.selectedChatIdx], a.ws.Chats[a.selectedChatIdx+1:]...)
	if len(a.ws.Chats) == 0 {
		activeID := a.ws.Settings.ActiveProvider
		a.ws.Chats = []ChatSession{CreateNewChat(activeID, a.ws.Settings.Providers[activeID].Model)}
	}
	if a.selectedChatIdx >= len(a.ws.Chats) {
		a.selectedChatIdx = len(a.ws.Chats) - 1
	}
	_, _ = SaveChats(a.ws.Paths, a.ws.Chats)
	a.refreshChatList()
	a.refreshActiveChatView()
	setWindowText(a.lblStatus, "Conversación eliminada.")
}

func (a *appState) sendCurrentMessage() {
	if a.busy {
		return
	}
	prompt := strings.TrimSpace(getWindowText(a.editComposer))
	if prompt == "" {
		return
	}
	if a.currentChat() == nil {
		a.createNewChat()
	}
	chat := a.currentChat()
	if chat == nil {
		return
	}

	providerID := a.ws.Settings.ActiveProvider
	cfg := a.ws.Settings.Providers[providerID]
	meta := GetProviderMeta(providerID)
	if meta.RequiresKey && strings.TrimSpace(cfg.APIKey) == "" {
		showMessage(a.hwndMain, "Falta API Key", fmt.Sprintf("Ingresa tu API key para %s antes de enviar mensajes.", meta.Name), mbOK|mbIconWarning)
		for i, p := range AllProviders() {
			if p.ID == providerID {
				a.selectedProvIdx = i
				break
			}
		}
		a.refreshProviderList()
		a.syncProviderControlsToSelected()
		a.switchView(1)
		procSetFocus.Call(a.editProvKey)
		return
	}

	now := NowISO()
	if len(chat.Messages) == 0 || chat.Title == "Nueva conversación" {
		chat.Title = DeriveChatTitle(prompt)
	}
	chat.Provider = providerID
	chat.Model = cfg.Model
	chat.UpdatedAt = now
	chat.Messages = append(chat.Messages, ChatMessage{
		ID:        NextID("msg"),
		Role:      "user",
		Content:   prompt,
		CreatedAt: now,
	})

	setWindowText(a.editComposer, "")
	_, _ = SaveChats(a.ws.Paths, a.ws.Chats)
	a.refreshChatList()
	a.refreshActiveChatView()

	history := SliceContextWindow(chat.Messages, a.ws.Settings.MaxContextMessages)
	systemPrompt := a.ws.Settings.SystemPrompt
	temperature := a.ws.Settings.Temperature
	chatID := chat.ID
	model := cfg.Model
	if strings.TrimSpace(model) == "" {
		model = meta.DefaultModel
	}

	a.setBusy(true)
	setWindowText(a.lblStatus, fmt.Sprintf("Consultando a %s (%s)...", meta.Name, model))

	hwnd := a.hwndMain
	go func() {
		reply, err := SendRequest(providerID, cfg, systemPrompt, temperature, history)
		a.mu.Lock()
		a.pendingReplies = append(a.pendingReplies, agentReplyResult{
			chatID:   chatID,
			provider: providerID,
			model:    model,
			reply:    reply,
			err:      err,
		})
		a.mu.Unlock()
		procPostMessageW.Call(hwnd, wmAppAgentReply, 0, 0)
	}()
}

func (a *appState) handleAgentReplies() {
	a.mu.Lock()
	results := a.pendingReplies
	a.pendingReplies = nil
	a.mu.Unlock()

	for _, res := range results {
		targetIdx := -1
		for i := range a.ws.Chats {
			if a.ws.Chats[i].ID == res.chatID {
				targetIdx = i
				break
			}
		}
		if res.err != nil {
			setWindowText(a.lblStatus, "Error: "+res.err.Error())
			showMessage(a.hwndMain, "Error del proveedor", res.err.Error(), mbOK|mbIconError)
			continue
		}
		if targetIdx >= 0 {
			now := NowISO()
			a.ws.Chats[targetIdx].UpdatedAt = now
			a.ws.Chats[targetIdx].Messages = append(a.ws.Chats[targetIdx].Messages, ChatMessage{
				ID:        NextID("msg"),
				Role:      "assistant",
				Content:   res.reply,
				CreatedAt: now,
				Provider:  string(res.provider),
				Model:     res.model,
			})
			_, _ = SaveChats(a.ws.Paths, a.ws.Chats)
		}
		setWindowText(a.lblStatus, fmt.Sprintf("Respuesta recibida de %s (%s).", GetProviderMeta(res.provider).Name, res.model))
	}

	a.setBusy(false)
	a.refreshChatList()
	a.refreshActiveChatView()
}

func (a *appState) saveCurrentProvider(activate bool) {
	providers := AllProviders()
	if a.selectedProvIdx < 0 || a.selectedProvIdx >= len(providers) {
		return
	}
	meta := providers[a.selectedProvIdx]
	cfg := ProviderConfig{
		APIKey:  strings.TrimSpace(getWindowText(a.editProvKey)),
		Model:   strings.TrimSpace(getWindowText(a.editProvModel)),
		BaseURL: strings.TrimSpace(getWindowText(a.editProvURL)),
	}
	if cfg.Model == "" {
		cfg.Model = meta.DefaultModel
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = meta.DefaultURL
	}
	a.ws.Settings.Providers[meta.ID] = cfg
	if activate {
		a.ws.Settings.ActiveProvider = meta.ID
	}
	if _, err := SaveSettings(a.ws.Paths, a.ws.Settings); err != nil {
		setWindowText(a.lblProvStatus, "Error guardando: "+err.Error())
		return
	}

	a.syncProviderControlsToSelected()
	a.refreshProviderList()
	a.refreshTopBar()
	a.refreshActiveChatView()

	if activate {
		setWindowText(a.lblProvStatus, fmt.Sprintf("Guardado y activado: %s (%s).", meta.Name, cfg.Model))
	} else {
		setWindowText(a.lblProvStatus, fmt.Sprintf("Configuración guardada localmente para %s.", meta.Name))
	}
}

func (a *appState) testSelectedProvider() {
	if a.testing {
		return
	}
	providers := AllProviders()
	meta := providers[a.selectedProvIdx]
	cfg := ProviderConfig{
		APIKey:  strings.TrimSpace(getWindowText(a.editProvKey)),
		Model:   strings.TrimSpace(getWindowText(a.editProvModel)),
		BaseURL: strings.TrimSpace(getWindowText(a.editProvURL)),
	}
	if cfg.Model == "" {
		cfg.Model = meta.DefaultModel
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = meta.DefaultURL
	}

	a.testing = true
	procEnableWindow.Call(a.btnTestProv, 0)
	setWindowText(a.lblProvStatus, fmt.Sprintf("Probando conexión con %s (%s)...", meta.Name, cfg.Model))

	hwnd := a.hwndMain
	go func() {
		reply, err := TestProviderConnection(meta.ID, cfg)
		a.mu.Lock()
		a.pendingTests = append(a.pendingTests, testReplyResult{
			provider: meta.ID,
			reply:    reply,
			err:      err,
		})
		a.mu.Unlock()
		procPostMessageW.Call(hwnd, wmAppTestReply, 0, 0)
	}()
}

func (a *appState) handleTestReplies() {
	a.mu.Lock()
	results := a.pendingTests
	a.pendingTests = nil
	a.mu.Unlock()

	for _, res := range results {
		name := GetProviderMeta(res.provider).Name
		if res.err != nil {
			setWindowText(a.lblProvStatus, fmt.Sprintf("Fallo al conectar con %s: %s", name, res.err.Error()))
		} else {
			preview := strings.Join(strings.Fields(res.reply), " ")
			if len(preview) > 90 {
				preview = preview[:90] + "..."
			}
			setWindowText(a.lblProvStatus, fmt.Sprintf("Conexión exitosa con %s: \"%s\"", name, preview))
		}
	}

	a.testing = false
	procEnableWindow.Call(a.btnTestProv, 1)
}

func (a *appState) saveAgentSettings() {
	prompt := strings.ReplaceAll(getWindowText(a.editSystemPrompt), "\r\n", "\n")
	temp, err := strconv.ParseFloat(strings.TrimSpace(getWindowText(a.editTemp)), 64)
	if err != nil {
		temp = 0.7
	}
	maxCtx, err := strconv.Atoi(strings.TrimSpace(getWindowText(a.editMaxCtx)))
	if err != nil {
		maxCtx = 16
	}
	chk, _, _ := procSendMessageW.Call(a.chkLightweight, bmGetCheck, 0, 0)

	a.ws.Settings.SystemPrompt = strings.TrimSpace(prompt)
	a.ws.Settings.Temperature = temp
	a.ws.Settings.MaxContextMessages = maxCtx
	a.ws.Settings.LightweightMode = chk == bstChecked
	NormalizeSettings(&a.ws.Settings)

	if _, err := SaveSettings(a.ws.Paths, a.ws.Settings); err != nil {
		setWindowText(a.lblAgentStatus, "Error: "+err.Error())
		return
	}
	a.syncAgentControls()
	a.refreshActiveChatView()
	setWindowText(a.lblAgentStatus, "Ajustes del agente guardados en settings.json.")
}

func (a *appState) toggleTheme() {
	if a.ws.Settings.Theme == "dark" {
		a.ws.Settings.Theme = "light"
	} else {
		a.ws.Settings.Theme = "dark"
	}
	_, _ = SaveSettings(a.ws.Paths, a.ws.Settings)
	a.rebuildBrushes()
	a.refreshTopBar()
	procInvalidateRect.Call(a.hwndMain, 0, 1)
}

func (a *appState) handleCommand(wParam, lParam uintptr) {
	id := int(wParam & 0xFFFF)
	code := int((wParam >> 16) & 0xFFFF)

	switch id {
	case idNavChat:
		a.switchView(0)
	case idNavProviders:
		a.switchView(1)
	case idNavAgent:
		a.switchView(2)
	case idNavStorage:
		a.switchView(3)
	case idBtnNewChat:
		a.createNewChat()
	case idBtnTheme:
		a.toggleTheme()
	case idBtnDeleteChat:
		a.deleteSelectedChat()
	case idBtnSend:
		a.sendCurrentMessage()
	case idBtnCopyReply:
		chat := a.currentChat()
		if chat == nil {
			return
		}
		lastReply := ""
		for i := len(chat.Messages) - 1; i >= 0; i-- {
			if chat.Messages[i].Role == "assistant" {
				lastReply = chat.Messages[i].Content
				break
			}
		}
		if lastReply == "" {
			setWindowText(a.lblStatus, "No hay ninguna respuesta del agente para copiar aún.")
			return
		}
		if copyTextToClipboard(a.hwndMain, lastReply) {
			setWindowText(a.lblStatus, "Última respuesta copiada al portapapeles de Windows.")
		}

	case idQuickProvider:
		if code == cbnSelChange {
			idx, _, _ := procSendMessageW.Call(a.comboQuickProv, cbGetCurSel, 0, 0)
			providers := AllProviders()
			if int(idx) >= 0 && int(idx) < len(providers) {
				a.ws.Settings.ActiveProvider = providers[idx].ID
				_, _ = SaveSettings(a.ws.Paths, a.ws.Settings)
				a.selectedProvIdx = int(idx)
				a.refreshProviderList()
				a.syncProviderControlsToSelected()
				a.refreshActiveChatView()
				setWindowText(a.lblStatus, fmt.Sprintf("Proveedor activo: %s.", providers[idx].Name))
			}
		}

	case idEditSearch:
		if code == enChange {
			a.refreshChatList()
		}

	case idListChats:
		if code == lbnSelChange {
			pos, _, _ := procSendMessageW.Call(a.listChats, lbGetCurSel, 0, 0)
			p := int(pos)
			if p >= 0 && p < len(a.filteredChatIdxs) {
				a.selectedChatIdx = a.filteredChatIdxs[p]
				a.refreshActiveChatView()
			}
		}

	case idListProviders:
		if code == lbnSelChange {
			pos, _, _ := procSendMessageW.Call(a.listProviders, lbGetCurSel, 0, 0)
			providers := AllProviders()
			if int(pos) >= 0 && int(pos) < len(providers) {
				a.selectedProvIdx = int(pos)
				a.syncProviderControlsToSelected()
				setWindowText(a.lblProvStatus, "")
			}
		}

	case idComboModelPreset:
		if code == cbnSelChange {
			pos, _, _ := procSendMessageW.Call(a.comboModelPreset, cbGetCurSel, 0, 0)
			meta := AllProviders()[a.selectedProvIdx]
			if int(pos) >= 0 && int(pos) < len(meta.Models) {
				setWindowText(a.editProvModel, meta.Models[pos])
			}
		}

	case idBtnToggleKey:
		a.showAPIKey = !a.showAPIKey
		if a.showAPIKey {
			procSendMessageW.Call(a.editProvKey, emSetPasswordChar, 0, 0)
			setWindowText(a.btnToggleKey, "Ocultar")
		} else {
			procSendMessageW.Call(a.editProvKey, emSetPasswordChar, '*', 0)
			setWindowText(a.btnToggleKey, "Mostrar")
		}
		procInvalidateRect.Call(a.editProvKey, 0, 1)

	case idBtnSaveProv:
		a.saveCurrentProvider(false)
	case idBtnUseProv:
		a.saveCurrentProvider(true)
	case idBtnTestProv:
		a.testSelectedProvider()
	case idBtnResetProv:
		meta := AllProviders()[a.selectedProvIdx]
		setWindowText(a.editProvModel, meta.DefaultModel)
		setWindowText(a.editProvURL, meta.DefaultURL)
		setWindowText(a.lblProvStatus, "Valores de modelo y URL restablecidos (pulsa Guardar para confirmar).")

	case idBtnApplyPreset:
		pos, _, _ := procSendMessageW.Call(a.comboPreset, cbGetCurSel, 0, 0)
		if int(pos) >= 0 && int(pos) < len(AgentPresets) {
			setWindowText(a.editSystemPrompt, NormalizeNewlines(AgentPresets[pos].Prompt))
			setWindowText(a.lblAgentStatus, "Plantilla aplicada (pulsa Guardar Configuración para persistir).")
		}

	case idBtnSaveAgent:
		a.saveAgentSettings()

	case idBtnOpenFolder:
		verb := toUTF16("open")
		dir := toUTF16(a.ws.Paths.DataDir)
		procShellExecuteW.Call(a.hwndMain, uintptr(unsafe.Pointer(&verb[0])), uintptr(unsafe.Pointer(&dir[0])), 0, 0, swShowNormal)
		runtime.KeepAlive(verb)
		runtime.KeepAlive(dir)

	case idBtnExportBackup:
		path, ok := saveBackupDialog(a.hwndMain)
		if !ok {
			return
		}
		chk, _, _ := procSendMessageW.Call(a.chkExportKeys, bmGetCheck, 0, 0)
		includeKeys := chk == bstChecked
		if err := ExportBackup(path, a.ws.Chats, a.ws.Settings, includeKeys); err != nil {
			showMessage(a.hwndMain, "Error exportando respaldo", err.Error(), mbOK|mbIconError)
			return
		}
		showMessage(a.hwndMain, "Respaldo exportado", "Se exportó correctamente el archivo JSON en:\n"+path, mbOK|mbIconInfo)

	case idBtnImportBackup:
		path, ok := openBackupDialog(a.hwndMain)
		if !ok {
			return
		}
		chats, importedSettings, err := ImportBackup(path)
		if err != nil {
			showMessage(a.hwndMain, "Error importando respaldo", err.Error(), mbOK|mbIconError)
			return
		}
		if len(chats) > 0 {
			a.ws.Chats = chats
			a.selectedChatIdx = 0
			_, _ = SaveChats(a.ws.Paths, a.ws.Chats)
		}
		if importedSettings != nil {
			// Preserve existing API keys if imported backup has empty keys
			for id, cfg := range importedSettings.Providers {
				if strings.TrimSpace(cfg.APIKey) == "" {
					if cur, ok := a.ws.Settings.Providers[id]; ok {
						cfg.APIKey = cur.APIKey
						importedSettings.Providers[id] = cfg
					}
				}
			}
			a.ws.Settings = *importedSettings
			_, _ = SaveSettings(a.ws.Paths, a.ws.Settings)
		}
		a.refreshTopBar()
		a.refreshProviderList()
		a.syncProviderControlsToSelected()
		a.syncAgentControls()
		a.refreshChatList()
		a.refreshActiveChatView()
		a.refreshStorageInfo()
		showMessage(a.hwndMain, "Respaldo importado", "Conversaciones y ajustes restaurados correctamente.", mbOK|mbIconInfo)

	case idBtnClearChats:
		if a.busy {
			return
		}
		res := showMessage(a.hwndMain, "Confirmar borrado", "¿Eliminar todo el historial de chats guardado en disco? (Tus API keys no se borrarán)", mbYesNo|mbIconWarning)
		if res != idYes {
			return
		}
		activeID := a.ws.Settings.ActiveProvider
		a.ws.Chats = []ChatSession{CreateNewChat(activeID, a.ws.Settings.Providers[activeID].Model)}
		a.selectedChatIdx = 0
		_, _ = SaveChats(a.ws.Paths, a.ws.Chats)
		a.refreshChatList()
		a.refreshActiveChatView()
		a.refreshStorageInfo()
	}
}

func mainWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	if ui == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}

	switch msg {
	case wmCreate:
		ui.hwndMain = hwnd
		ui.dpi = detectWindowDPI(hwnd)
		ui.createFonts()
		ui.rebuildBrushes()
		ui.initControls()
		return 0

	case wmSize:
		ui.layoutControls()
		return 0

	case wmGetMinMaxInfo:
		var mmi minMaxInfo
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&mmi)), lParam, unsafe.Sizeof(mmi))
		mmi.ptMinTrackSize = pointStruct{x: ui.scale(720), y: ui.scale(520)}
		procRtlMoveMemory.Call(lParam, uintptr(unsafe.Pointer(&mmi)), unsafe.Sizeof(mmi))
		return 0

	case wmDpiChanged:
		newDPI := uint32(wParam & 0xFFFF)
		if newDPI >= 96 {
			ui.dpi = newDPI
			ui.createFonts()
			ui.applyFontsToControls()
		}
		var suggested rectStruct
		procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&suggested)), lParam, unsafe.Sizeof(suggested))
		moveHwnd(hwnd, suggested.left, suggested.top, suggested.right-suggested.left, suggested.bottom-suggested.top)
		ui.layoutControls()
		return 0

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 && ui.brushWindow != 0 {
			procFillRect.Call(hdc, uintptr(unsafe.Pointer(&ps.rcPaint)), ui.brushWindow)
		}
		procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0

	case wmCtlColorStat:
		pal := currentPalette(ui.ws.Settings.Theme)
		if lParam == ui.editTranscript || lParam == ui.editStorInfo {
			procSetTextColor.Call(wParam, pal.text)
			procSetBkColor.Call(wParam, pal.surface)
			procSetBkMode.Call(wParam, opaqueMode)
			return ui.brushSurface
		}
		if lParam == ui.lblStatus || lParam == ui.lblProvDesc || lParam == ui.lblStorageHint {
			procSetTextColor.Call(wParam, pal.muted)
		} else {
			procSetTextColor.Call(wParam, pal.text)
		}
		procSetBkColor.Call(wParam, pal.bg)
		procSetBkMode.Call(wParam, opaqueMode)
		return ui.brushWindow

	case wmCtlColorEdit, wmCtlColorList:
		pal := currentPalette(ui.ws.Settings.Theme)
		procSetTextColor.Call(wParam, pal.text)
		procSetBkColor.Call(wParam, pal.surface)
		procSetBkMode.Call(wParam, opaqueMode)
		return ui.brushSurface

	case wmCommand:
		ui.handleCommand(wParam, lParam)
		return 0

	case wmAppAgentReply:
		ui.handleAgentReplies()
		return 0

	case wmAppTestReply:
		ui.handleTestReplies()
		return 0

	case wmDestroy:
		ui.destroyFonts()
		if ui.brushWindow != 0 {
			procDeleteObject.Call(ui.brushWindow)
			ui.brushWindow = 0
		}
		if ui.brushSurface != 0 {
			procDeleteObject.Call(ui.brushSurface)
			ui.brushSurface = 0
		}
		procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func composerSubclassProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	orig := uintptr(0)
	if ui != nil {
		orig = ui.origProcs[hwnd]
	}

	switch msg {
	case wmKeyDown:
		ctrlState, _, _ := procGetKeyState.Call(vkControl)
		shiftState, _, _ := procGetKeyState.Call(vkShift)
		ctrlDown := int16(ctrlState) < 0
		shiftDown := int16(shiftState) < 0

		if ctrlDown && (wParam == 'A' || wParam == 'a') {
			procSendMessageW.Call(hwnd, emSetSel, 0, ^uintptr(0))
			return 0
		}
		if wParam == vkReturn && !shiftDown && !ctrlDown {
			if ui != nil {
				ui.sendCurrentMessage()
			}
			return 0
		}

	case wmChar:
		if wParam == 1 { // Ctrl+A ASCII bell suppression
			return 0
		}
		if wParam == '\r' {
			shiftState, _, _ := procGetKeyState.Call(vkShift)
			ctrlState, _, _ := procGetKeyState.Call(vkControl)
			if int16(shiftState) >= 0 && int16(ctrlState) >= 0 {
				return 0
			}
		}
	}

	if orig != 0 {
		ret, _, _ := procCallWindowProcW.Call(orig, hwnd, msg, wParam, lParam)
		return ret
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func selectAllSubclassProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	orig := uintptr(0)
	if ui != nil {
		orig = ui.origProcs[hwnd]
	}

	switch msg {
	case wmKeyDown:
		if wParam == 'A' || wParam == 'a' {
			ctrlState, _, _ := procGetKeyState.Call(vkControl)
			if int16(ctrlState) < 0 {
				procSendMessageW.Call(hwnd, emSetSel, 0, ^uintptr(0))
				return 0
			}
		}
	case wmChar:
		if wParam == 1 {
			return 0
		}
	}

	if orig != 0 {
		ret, _, _ := procCallWindowProcW.Call(orig, hwnd, msg, wParam, lParam)
		return ret
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func runNativeApp() {
	enableDPIAwareness()

	icc := initCommonControlsExStruct{
		dwSize: uint32(unsafe.Sizeof(initCommonControlsExStruct{})),
		dwICC:  iccStandardClasses,
	}
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	ws, err := LoadWorkspace()
	if err != nil {
		showMessage(0, "Kite Agent", "Error inicializando almacenamiento local:\n"+err.Error(), mbOK|mbIconError)
		os.Exit(1)
	}

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	ui = &appState{
		hInstance: hInstance,
		ws:        ws,
		origProcs: make(map[uintptr]uintptr, 4),
	}
	for i, p := range AllProviders() {
		if p.ID == ws.Settings.ActiveProvider {
			ui.selectedProvIdx = i
			break
		}
	}

	cbMainWndProc = syscall.NewCallback(mainWndProc)
	cbComposerSubclassProc = syscall.NewCallback(composerSubclassProc)
	cbSelectAllSubclassProc = syscall.NewCallback(selectAllSubclassProc)

	className := toUTF16("KiteAgentNativeWin32Class")
	hIcon, _, _ := procLoadIconW.Call(0, idiApplication)
	hCursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		style:         0,
		lpfnWndProc:   cbMainWndProc,
		hInstance:     hInstance,
		hIcon:         hIcon,
		hCursor:       hCursor,
		hbrBackground: 0,
		lpszClassName: &className[0],
		hIconSm:       hIcon,
	}
	atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(className)
	if atom == 0 {
		showMessage(0, "Kite Agent", fmt.Sprintf("No se pudo registrar la ventana Win32: %v", regErr), mbOK|mbIconError)
		os.Exit(1)
	}

	title := toUTF16("Kite Agent — Asistente de IA Nativo (Zero-Install)")
	dpi := detectWindowDPI(0)
	initW := (1040*dpi + 48) / 96
	initH := (700*dpi + 48) / 96

	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(&className[0])),
		uintptr(unsafe.Pointer(&title[0])),
		uintptr(wsOverlappedWindow|wsClipChildren),
		cwUseDefault, cwUseDefault,
		uintptr(initW), uintptr(initH),
		0, 0, hInstance, 0,
	)
	runtime.KeepAlive(className)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		showMessage(0, "Kite Agent", fmt.Sprintf("No se pudo crear la ventana principal: %v", createErr), mbOK|mbIconError)
		os.Exit(1)
	}

	procShowWindow.Call(hwnd, swShow)
	procUpdateWindow.Call(hwnd)
	procSetFocus.Call(ui.editComposer)

	var msg msgStruct
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
