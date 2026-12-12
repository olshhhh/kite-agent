use crate::app_state::{
    create_id, create_new_chat, derive_chat_title, filter_chat_indices,
    format_conversation_text, now_millis, slice_context_window, AgentSettings, ChatMessage,
    ChatSession, MessageRole, ProviderConfig, ProviderId, AGENT_PRESETS,
};
use crate::providers::{create_shared_http_agent, send_request, ProviderReply};
use crate::storage::{
    export_backup, format_bytes, import_backup, load_workspace, save_chats, save_settings,
    StorageInfo,
};
use core::ffi::c_void;
use std::collections::BTreeMap;
use std::path::PathBuf;
use std::ptr;
use windows_sys::Win32::Foundation::{BOOL, COLORREF, FALSE, HWND, LPARAM, LRESULT, RECT, TRUE, WPARAM};
use windows_sys::Win32::Graphics::Gdi::{
    CreateFontW, CreateSolidBrush, DeleteObject, FillRect, GetDeviceCaps, InvalidateRect,
    ReleaseDC, SetBkColor, SetBkMode, SetTextColor, CLEARTYPE_QUALITY, CLIP_DEFAULT_PRECIS,
    DEFAULT_CHARSET, DEFAULT_PITCH, FF_DONTCARE, FW_NORMAL, FW_SEMIBOLD, HBRUSH, HDC, HFONT,
    LOGPIXELSY, OPAQUE, OUT_DEFAULT_PRECIS, TRANSPARENT,
};
use windows_sys::Win32::System::DataExchange::{
    CloseClipboard, EmptyClipboard, OpenClipboard, SetClipboardData,
};
use windows_sys::Win32::System::LibraryLoader::{GetModuleHandleW, GetProcAddress};
use windows_sys::Win32::System::Memory::{
    GlobalAlloc, GlobalFree, GlobalLock, GlobalUnlock, GMEM_MOVEABLE,
};
use windows_sys::Win32::UI::Controls::{
    DefSubclassProc, InitCommonControlsEx, RemoveWindowSubclass, SetWindowSubclass,
    ICC_STANDARD_CLASSES, ICC_WIN95_CLASSES, INITCOMMONCONTROLSEX,
};
use windows_sys::Win32::UI::Controls::Dialogs::{
    GetOpenFileNameW, GetSaveFileNameW, OFN_FILEMUSTEXIST, OFN_NOCHANGEDIR, OFN_OVERWRITEPROMPT,
    OFN_PATHMUSTEXIST, OPENFILENAMEW,
};
use windows_sys::Win32::UI::Input::KeyboardAndMouse::{
    EnableWindow, GetKeyState, SetFocus, VK_CONTROL, VK_RETURN, VK_SHIFT,
};
use windows_sys::Win32::UI::WindowsAndMessaging::{
    CreateWindowExW, DefWindowProcW, DispatchMessageW, GetClientRect, GetMessageW,
    GetWindowLongPtrW, GetWindowTextLengthW, GetWindowTextW, LoadCursorW, MessageBoxW,
    MoveWindow, PostMessageW, PostQuitMessage, RegisterClassExW, SendMessageW,
    SetWindowLongPtrW, SetWindowTextW, ShowWindow, TranslateMessage, UpdateWindow, BM_GETCHECK,
    BM_SETCHECK, BN_CLICKED, BS_AUTOCHECKBOX, BS_DEFPUSHBUTTON, BS_PUSHBUTTON, BST_CHECKED,
    BST_UNCHECKED, CB_ADDSTRING, CB_GETCURSEL, CB_RESETCONTENT, CB_SETCURSEL, CBN_SELCHANGE,
    CBS_DROPDOWNLIST, CREATESTRUCTW, CW_USEDEFAULT, EN_CHANGE, ES_AUTOHSCROLL, ES_AUTOVSCROLL,
    ES_MULTILINE, ES_PASSWORD, ES_READONLY, GWLP_USERDATA, HMENU, IDC_ARROW, IDYES,
    LBN_SELCHANGE, LBS_NOINTEGRALHEIGHT, LBS_NOTIFY, LB_ADDSTRING, LB_GETCURSEL,
    LB_RESETCONTENT, LB_SETCURSEL, MB_ICONERROR, MB_ICONINFORMATION, MB_ICONWARNING, MB_OK,
    MB_YESNO, MINMAXINFO, SS_LEFT, SW_HIDE, SW_SHOW, WM_COMMAND, WM_CREATE, WM_CTLCOLORBTN,
    WM_CTLCOLOREDIT, WM_CTLCOLORLISTBOX, WM_CTLCOLORSTATIC, WM_DESTROY, WM_ERASEBKGND,
    WM_GETMINMAXINFO, WM_KEYDOWN, WM_SETFONT, WM_SIZE, WM_USER, WNDCLASSEXW,
    WS_CHILD, WS_EX_CLIENTEDGE, WS_OVERLAPPEDWINDOW, WS_TABSTOP, WS_VISIBLE, WS_VSCROLL,
};

// ABI-stable Win32 EDIT control messages
const EM_SETSEL: u32 = 0x00B1;
const EM_SCROLLCARET: u32 = 0x00B7;
const EM_LIMITTEXT: u32 = 0x00C5;
const EM_SETPASSWORDCHAR: u32 = 0x00CC;

// Custom async messages posted from background worker threads
const WM_APP_SEND_MESSAGE: u32 = WM_USER + 1;
const WM_APP_AGENT_REPLY: u32 = WM_USER + 2;
const WM_APP_TEST_REPLY: u32 = WM_USER + 3;

const fn rgb(r: u8, g: u8, b: u8) -> COLORREF {
    (r as u32) | ((g as u32) << 8) | ((b as u32) << 16)
}

// Control IDs
const ID_NAV_CHAT: u16 = 101;
const ID_NAV_PROVIDERS: u16 = 102;
const ID_NAV_AGENT: u16 = 103;
const ID_NAV_STORAGE: u16 = 104;
const ID_QUICK_PROVIDER: u16 = 105;
const ID_THEME_BTN: u16 = 106;

// Chat view
const ID_NEW_CHAT: u16 = 201;
const ID_DELETE_CHAT: u16 = 202;
const ID_SEARCH_EDIT: u16 = 203;
const ID_CHAT_LIST: u16 = 204;
const ID_CHAT_HEADER: u16 = 205;
const ID_CHAT_TRANSCRIPT: u16 = 206;
const ID_CHAT_COMPOSER: u16 = 207;
const ID_SEND_BTN: u16 = 208;
const ID_COPY_LAST: u16 = 209;

// Providers view
const ID_PROV_LIST: u16 = 301;
const ID_PROV_APIKEY: u16 = 302;
const ID_PROV_SHOWKEY: u16 = 303;
const ID_PROV_MODEL_COMBO: u16 = 304;
const ID_PROV_CUSTOM_MODEL: u16 = 305;
const ID_PROV_BASEURL: u16 = 306;
const ID_PROV_TEST_BTN: u16 = 307;
const ID_PROV_SAVE_BTN: u16 = 308;
const ID_PROV_STATUS: u16 = 309;

// Agent view
const ID_AGENT_PRESET: u16 = 401;
const ID_AGENT_PROMPT: u16 = 402;
const ID_AGENT_TEMP: u16 = 403;
const ID_AGENT_MAXTOK: u16 = 404;
const ID_AGENT_CONTEXT: u16 = 405;
const ID_AGENT_LIGHTWEIGHT: u16 = 406;
const ID_AGENT_SAVE_BTN: u16 = 407;
const ID_AGENT_STATUS: u16 = 408;

// Storage view
const ID_STOR_INFO: u16 = 501;
const ID_STOR_PORTABLE: u16 = 502;
const ID_STOR_INCLUDE_KEYS: u16 = 503;
const ID_STOR_EXPORT: u16 = 504;
const ID_STOR_IMPORT: u16 = 505;
const ID_STOR_CLEAR: u16 = 506;
const ID_STOR_STATUS: u16 = 507;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum ActiveView {
    Chat,
    Providers,
    Agent,
    Storage,
}

struct AsyncAgentResult {
    chat_id: String,
    provider: ProviderId,
    model: String,
    result: Result<ProviderReply, String>,
}

struct AsyncTestResult {
    result: Result<String, String>,
}

struct ThemePalette {
    bg_window: COLORREF,
    bg_surface: COLORREF,
    text_primary: COLORREF,
    brush_window: HBRUSH,
    brush_surface: HBRUSH,
}

impl ThemePalette {
    unsafe fn new(dark: bool) -> Self {
        let (bg_window, bg_surface, text_primary) = if dark {
            (rgb(18, 18, 22), rgb(28, 28, 34), rgb(244, 244, 245))
        } else {
            (rgb(245, 246, 248), rgb(255, 255, 255), rgb(24, 24, 27))
        };
        Self {
            bg_window,
            bg_surface,
            text_primary,
            brush_window: CreateSolidBrush(bg_window),
            brush_surface: CreateSolidBrush(bg_surface),
        }
    }

    unsafe fn dispose(&mut self) {
        if !self.brush_window.is_null() {
            DeleteObject(self.brush_window as *mut c_void);
            self.brush_window = ptr::null_mut();
        }
        if !self.brush_surface.is_null() {
            DeleteObject(self.brush_surface as *mut c_void);
            self.brush_surface = ptr::null_mut();
        }
    }
}

struct Controls {
    // Top bar
    btn_nav_chat: HWND,
    btn_nav_providers: HWND,
    btn_nav_agent: HWND,
    btn_nav_storage: HWND,
    combo_quick_provider: HWND,
    btn_theme: HWND,

    // Chat view
    btn_new_chat: HWND,
    btn_delete_chat: HWND,
    edit_search: HWND,
    list_chats: HWND,
    lbl_chat_header: HWND,
    btn_copy_last: HWND,
    edit_transcript: HWND,
    edit_composer: HWND,
    btn_send: HWND,

    // Providers view
    list_providers: HWND,
    lbl_prov_title: HWND,
    lbl_prov_key: HWND,
    edit_prov_key: HWND,
    chk_show_key: HWND,
    lbl_prov_model: HWND,
    combo_prov_model: HWND,
    lbl_prov_custom: HWND,
    edit_prov_custom: HWND,
    lbl_prov_url: HWND,
    edit_prov_url: HWND,
    btn_prov_test: HWND,
    btn_prov_save: HWND,
    lbl_prov_status: HWND,

    // Agent view
    lbl_agent_preset: HWND,
    combo_agent_preset: HWND,
    lbl_agent_prompt: HWND,
    edit_agent_prompt: HWND,
    lbl_agent_temp: HWND,
    edit_agent_temp: HWND,
    lbl_agent_maxtok: HWND,
    edit_agent_maxtok: HWND,
    lbl_agent_ctx: HWND,
    edit_agent_ctx: HWND,
    chk_lightweight: HWND,
    btn_agent_save: HWND,
    lbl_agent_status: HWND,

    // Storage view
    edit_stor_info: HWND,
    chk_stor_portable: HWND,
    chk_stor_keys: HWND,
    btn_stor_export: HWND,
    btn_stor_import: HWND,
    btn_stor_clear: HWND,
    lbl_stor_status: HWND,
}

impl Default for Controls {
    fn default() -> Self {
        Self {
            btn_nav_chat: ptr::null_mut(),
            btn_nav_providers: ptr::null_mut(),
            btn_nav_agent: ptr::null_mut(),
            btn_nav_storage: ptr::null_mut(),
            combo_quick_provider: ptr::null_mut(),
            btn_theme: ptr::null_mut(),
            btn_new_chat: ptr::null_mut(),
            btn_delete_chat: ptr::null_mut(),
            edit_search: ptr::null_mut(),
            list_chats: ptr::null_mut(),
            lbl_chat_header: ptr::null_mut(),
            btn_copy_last: ptr::null_mut(),
            edit_transcript: ptr::null_mut(),
            edit_composer: ptr::null_mut(),
            btn_send: ptr::null_mut(),
            list_providers: ptr::null_mut(),
            lbl_prov_title: ptr::null_mut(),
            lbl_prov_key: ptr::null_mut(),
            edit_prov_key: ptr::null_mut(),
            chk_show_key: ptr::null_mut(),
            lbl_prov_model: ptr::null_mut(),
            combo_prov_model: ptr::null_mut(),
            lbl_prov_custom: ptr::null_mut(),
            edit_prov_custom: ptr::null_mut(),
            lbl_prov_url: ptr::null_mut(),
            edit_prov_url: ptr::null_mut(),
            btn_prov_test: ptr::null_mut(),
            btn_prov_save: ptr::null_mut(),
            lbl_prov_status: ptr::null_mut(),
            lbl_agent_preset: ptr::null_mut(),
            combo_agent_preset: ptr::null_mut(),
            lbl_agent_prompt: ptr::null_mut(),
            edit_agent_prompt: ptr::null_mut(),
            lbl_agent_temp: ptr::null_mut(),
            edit_agent_temp: ptr::null_mut(),
            lbl_agent_maxtok: ptr::null_mut(),
            edit_agent_maxtok: ptr::null_mut(),
            lbl_agent_ctx: ptr::null_mut(),
            edit_agent_ctx: ptr::null_mut(),
            chk_lightweight: ptr::null_mut(),
            btn_agent_save: ptr::null_mut(),
            lbl_agent_status: ptr::null_mut(),
            edit_stor_info: ptr::null_mut(),
            chk_stor_portable: ptr::null_mut(),
            chk_stor_keys: ptr::null_mut(),
            btn_stor_export: ptr::null_mut(),
            btn_stor_import: ptr::null_mut(),
            btn_stor_clear: ptr::null_mut(),
            lbl_stor_status: ptr::null_mut(),
        }
    }
}

struct AppWindowState {
    http_agent: ureq::Agent,
    chats: Vec<ChatSession>,
    filtered_indices: Vec<usize>,
    active_chat_index: usize,
    settings: AgentSettings,
    storage_info: StorageInfo,
    active_view: ActiveView,
    selected_provider_in_tab: ProviderId,
    draft_providers: BTreeMap<ProviderId, ProviderConfig>,
    is_sending: bool,
    is_testing: bool,
    dpi: i32,
    font_ui: HFONT,
    font_bold: HFONT,
    font_mono: HFONT,
    palette: ThemePalette,
    controls: Controls,
}

fn to_wide(s: &str) -> Vec<u16> {
    let mut v: Vec<u16> = s.encode_utf16().collect();
    v.push(0);
    v
}

unsafe fn set_text(hwnd: HWND, s: &str) {
    let w = to_wide(s);
    SetWindowTextW(hwnd, w.as_ptr());
}

unsafe fn get_text(hwnd: HWND) -> String {
    let len = GetWindowTextLengthW(hwnd);
    if len <= 0 {
        return String::new();
    }
    let mut buf = vec![0u16; (len as usize) + 1];
    let copied = GetWindowTextW(hwnd, buf.as_mut_ptr(), buf.len() as i32);
    if copied <= 0 {
        return String::new();
    }
    String::from_utf16_lossy(&buf[..copied as usize])
}

unsafe fn enable_dpi_awareness() {
    let user32_name = to_wide("user32.dll");
    let user32 = GetModuleHandleW(user32_name.as_ptr());
    if user32.is_null() {
        return;
    }

    type SetDpiCtxFn = unsafe extern "system" fn(*mut c_void) -> BOOL;
    type SetDpiAwareFn = unsafe extern "system" fn() -> BOOL;

    let proc_ctx = GetProcAddress(user32, b"SetProcessDpiAwarenessContext\0".as_ptr());
    if let Some(f) = proc_ctx {
        let func: SetDpiCtxFn = std::mem::transmute(f);
        // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
        if func((-4isize) as *mut c_void) != 0 {
            return;
        }
    }

    let proc_aware = GetProcAddress(user32, b"SetProcessDPIAware\0".as_ptr());
    if let Some(f) = proc_aware {
        let func: SetDpiAwareFn = std::mem::transmute(f);
        let _ = func();
    }
}

unsafe fn query_dpi(hwnd: HWND) -> i32 {
    let user32_name = to_wide("user32.dll");
    let user32 = GetModuleHandleW(user32_name.as_ptr());
    if !user32.is_null() {
        type GetDpiFn = unsafe extern "system" fn(HWND) -> u32;
        if let Some(f) = GetProcAddress(user32, b"GetDpiForWindow\0".as_ptr()) {
            let func: GetDpiFn = std::mem::transmute(f);
            let dpi = func(hwnd);
            if dpi >= 72 {
                return dpi as i32;
            }
        }
    }

    let hdc = GetDC(hwnd);
    let dpi = if !hdc.is_null() {
        let d = GetDeviceCaps(hdc, LOGPIXELSY);
        ReleaseDC(hwnd, hdc);
        d
    } else {
        96
    };
    if dpi >= 72 {
        dpi
    } else {
        96
    }
}

fn s_px(px: i32, dpi: i32) -> i32 {
    (px * dpi + 48) / 96
}

unsafe fn create_app_font(face: &str, pt_size: i32, weight: i32, dpi: i32) -> HFONT {
    let height = -((pt_size * dpi) / 72);
    let w_face = to_wide(face);
    CreateFontW(
        height,
        0,
        0,
        0,
        weight,
        0,
        0,
        0,
        DEFAULT_CHARSET as u32,
        OUT_DEFAULT_PRECIS as u32,
        CLIP_DEFAULT_PRECIS as u32,
        CLEARTYPE_QUALITY as u32,
        (DEFAULT_PITCH | FF_DONTCARE) as u32,
        w_face.as_ptr(),
    )
}

unsafe fn set_font(hwnd: HWND, font: HFONT) {
    SendMessageW(hwnd, WM_SETFONT, font as usize, TRUE as LPARAM);
}

unsafe fn make_child(
    parent: HWND,
    hinst: *mut c_void,
    class_name: &str,
    text: &str,
    ex_style: u32,
    style: u32,
    id: u16,
    font: HFONT,
) -> HWND {
    let w_class = to_wide(class_name);
    let w_text = to_wide(text);
    let hwnd = CreateWindowExW(
        ex_style,
        w_class.as_ptr(),
        w_text.as_ptr(),
        WS_CHILD | WS_VISIBLE | style,
        0,
        0,
        10,
        10,
        parent,
        id as usize as HMENU,
        hinst,
        ptr::null(),
    );
    if !hwnd.is_null() && !font.is_null() {
        set_font(hwnd, font);
    }
    hwnd
}

unsafe extern "system" fn composer_subclass_proc(
    hwnd: HWND,
    umsg: u32,
    wparam: WPARAM,
    lparam: LPARAM,
    _uidsubclass: usize,
    dwrefdata: usize,
) -> LRESULT {
    if umsg == WM_KEYDOWN {
        if wparam == VK_RETURN as usize {
            let shift_down = (GetKeyState(VK_SHIFT as i32) as u16 & 0x8000) != 0;
            if !shift_down {
                let parent = dwrefdata as HWND;
                PostMessageW(parent, WM_APP_SEND_MESSAGE, 0, 0);
                return 0;
            }
        } else if wparam == ('A' as usize) {
            let ctrl_down = (GetKeyState(VK_CONTROL as i32) as u16 & 0x8000) != 0;
            if ctrl_down {
                SendMessageW(hwnd, EM_SETSEL, 0, -1);
                return 0;
            }
        }
    }
    DefSubclassProc(hwnd, umsg, wparam, lparam)
}

unsafe extern "system" fn select_all_subclass_proc(
    hwnd: HWND,
    umsg: u32,
    wparam: WPARAM,
    lparam: LPARAM,
    _uidsubclass: usize,
    _dwrefdata: usize,
) -> LRESULT {
    if umsg == WM_KEYDOWN && wparam == ('A' as usize) {
        let ctrl_down = (GetKeyState(VK_CONTROL as i32) as u16 & 0x8000) != 0;
        if ctrl_down {
            SendMessageW(hwnd, EM_SETSEL, 0, -1);
            return 0;
        }
    }
    DefSubclassProc(hwnd, umsg, wparam, lparam)
}

unsafe fn copy_text_to_clipboard(hwnd: HWND, text: &str) -> bool {
    const CF_UNICODETEXT: u32 = 13;
    let wide = to_wide(text);
    let byte_len = wide.len() * std::mem::size_of::<u16>();

    if OpenClipboard(hwnd) == 0 {
        return false;
    }
    EmptyClipboard();

    let hmem = GlobalAlloc(GMEM_MOVEABLE, byte_len);
    if hmem.is_null() {
        CloseClipboard();
        return false;
    }

    let dst = GlobalLock(hmem) as *mut u16;
    if dst.is_null() {
        GlobalFree(hmem);
        CloseClipboard();
        return false;
    }
    ptr::copy_nonoverlapping(wide.as_ptr(), dst, wide.len());
    GlobalUnlock(hmem);

    if SetClipboardData(CF_UNICODETEXT, hmem).is_null() {
        GlobalFree(hmem);
        CloseClipboard();
        return false;
    }

    CloseClipboard();
    true
}

unsafe fn populate_quick_provider_combo(state: &AppWindowState) {
    let combo = state.controls.combo_quick_provider;
    SendMessageW(combo, CB_RESETCONTENT, 0, 0);
    for p in ProviderId::ALL {
        let ready = state
            .settings
            .providers
            .get(&p)
            .map(|c| c.is_configured(p))
            .unwrap_or(false);
        let label = if ready {
            p.short_name().to_string()
        } else {
            format!("{} (sin clave)", p.short_name())
        };
        let w = to_wide(&label);
        SendMessageW(combo, CB_ADDSTRING, 0, w.as_ptr() as LPARAM);
    }
    SendMessageW(
        combo,
        CB_SETCURSEL,
        state.settings.active_provider.index(),
        0,
    );
}

unsafe fn refresh_chat_list(state: &mut AppWindowState) {
    let query = get_text(state.controls.edit_search);
    state.filtered_indices = filter_chat_indices(&state.chats, &query);

    let list = state.controls.list_chats;
    SendMessageW(list, LB_RESETCONTENT, 0, 0);

    let mut selected_list_pos: isize = -1;
    for (pos, &chat_idx) in state.filtered_indices.iter().enumerate() {
        let c = &state.chats[chat_idx];
        let label = format!("{} ({})", c.title, c.messages.len());
        let w = to_wide(&label);
        SendMessageW(list, LB_ADDSTRING, 0, w.as_ptr() as LPARAM);
        if chat_idx == state.active_chat_index {
            selected_list_pos = pos as isize;
        }
    }

    if selected_list_pos >= 0 {
        SendMessageW(list, LB_SETCURSEL, selected_list_pos as usize, 0);
    }
}

unsafe fn refresh_active_transcript(state: &AppWindowState) {
    set_text(state.controls.btn_copy_last, "Copiar respuesta");
    let cfg = state.settings.active_config();
    let active_model = cfg.effective_model(state.settings.active_provider);

    if let Some(chat) = state.chats.get(state.active_chat_index) {
        let header = format!(
            "{}  |  {} ({})",
            chat.title,
            state.settings.active_provider.display_name(),
            active_model
        );
        set_text(state.controls.lbl_chat_header, &header);

        let body = format_conversation_text(
            chat,
            state.settings.lightweight_mode,
            state.settings.active_provider,
            &active_model,
        );
        set_text(state.controls.edit_transcript, &body);
        let len = GetWindowTextLengthW(state.controls.edit_transcript);
        SendMessageW(
            state.controls.edit_transcript,
            EM_SETSEL,
            len as usize,
            len as LPARAM,
        );
        SendMessageW(state.controls.edit_transcript, EM_SCROLLCARET, 0, 0);
    }
}

unsafe fn load_provider_into_form(state: &AppWindowState, p: ProviderId) {
    let cfg = state
        .draft_providers
        .get(&p)
        .cloned()
        .unwrap_or_else(|| ProviderConfig::default_for(p));

    let title = format!(
        "{}{}",
        p.display_name(),
        if p == state.settings.active_provider {
            "  [Activo]"
        } else {
            ""
        }
    );
    set_text(state.controls.lbl_prov_title, &title);

    let key_lbl = if p.requires_api_key() {
        "API Key (requerida):"
    } else {
        "API Key (opcional para servidor local):"
    };
    set_text(state.controls.lbl_prov_key, key_lbl);
    set_text(state.controls.edit_prov_key, &cfg.api_key);
    set_text(state.controls.edit_prov_custom, &cfg.custom_model);
    set_text(state.controls.edit_prov_url, &cfg.base_url);

    let combo = state.controls.combo_prov_model;
    SendMessageW(combo, CB_RESETCONTENT, 0, 0);
    let models = p.default_models();
    let mut sel_idx = 0usize;
    for (i, m) in models.iter().enumerate() {
        let w = to_wide(m);
        SendMessageW(combo, CB_ADDSTRING, 0, w.as_ptr() as LPARAM);
        if *m == cfg.model {
            sel_idx = i;
        }
    }
    SendMessageW(combo, CB_SETCURSEL, sel_idx, 0);
}

unsafe fn sync_provider_draft_from_form(state: &mut AppWindowState, p: ProviderId) {
    let api_key = get_text(state.controls.edit_prov_key);
    let custom_model = get_text(state.controls.edit_prov_custom);
    let base_url = get_text(state.controls.edit_prov_url);
    let model_idx = SendMessageW(state.controls.combo_prov_model, CB_GETCURSEL, 0, 0);
    let models = p.default_models();
    let model = if model_idx >= 0 && (model_idx as usize) < models.len() {
        models[model_idx as usize].to_string()
    } else {
        models[0].to_string()
    };

    state.draft_providers.insert(
        p,
        ProviderConfig {
            api_key,
            base_url,
            model,
            custom_model,
        },
    );
}

unsafe fn refresh_providers_list(state: &AppWindowState) {
    let list = state.controls.list_providers;
    SendMessageW(list, LB_RESETCONTENT, 0, 0);
    for p in ProviderId::ALL {
        let ready = state
            .draft_providers
            .get(&p)
            .map(|c| c.is_configured(p))
            .unwrap_or(false);
        let mark = if p == state.settings.active_provider {
            "Activo"
        } else if ready {
            "Listo"
        } else {
            "Sin clave"
        };
        let label = format!("{} ({mark})", p.short_name());
        let w = to_wide(&label);
        SendMessageW(list, LB_ADDSTRING, 0, w.as_ptr() as LPARAM);
    }
    SendMessageW(list, LB_SETCURSEL, state.selected_provider_in_tab.index(), 0);
}

unsafe fn load_agent_into_form(state: &AppWindowState) {
    let combo = state.controls.combo_agent_preset;
    SendMessageW(combo, CB_RESETCONTENT, 0, 0);
    for (name, _) in AGENT_PRESETS {
        let w = to_wide(name);
        SendMessageW(combo, CB_ADDSTRING, 0, w.as_ptr() as LPARAM);
    }
    let idx = state
        .settings
        .agent_preset_index
        .min(AGENT_PRESETS.len().saturating_sub(1));
    SendMessageW(combo, CB_SETCURSEL, idx, 0);

    set_text(state.controls.edit_agent_prompt, &state.settings.system_prompt);
    set_text(
        state.controls.edit_agent_temp,
        &format!("{:.1}", state.settings.temperature),
    );
    set_text(
        state.controls.edit_agent_maxtok,
        &state.settings.max_tokens.to_string(),
    );
    set_text(
        state.controls.edit_agent_ctx,
        &state.settings.max_context_messages.to_string(),
    );
    SendMessageW(
        state.controls.chk_lightweight,
        BM_SETCHECK,
        if state.settings.lightweight_mode {
            BST_CHECKED as usize
        } else {
            BST_UNCHECKED as usize
        },
        0,
    );
}

unsafe fn refresh_storage_panel(state: &AppWindowState) {
    let total_msgs: usize = state.chats.iter().map(|c| c.messages.len()).sum();
    let info = format!(
        "Modo de almacenamiento: {}\r\nCarpeta activa en disco:\r\n{}\r\n\r\nChats guardados: {}\r\nMensajes totales: {}\r\nEspacio utilizado: {}\r\n\r\nEn modo Portable Zero-Install, al copiar el ejecutable (.exe) a otra PC o memoria USB, toda tu configuración e historial viajan dentro de la carpeta ./kite-data/ sin requerir instalación ni WebView.",
        state.storage_info.mode_label,
        state.storage_info.data_dir.display(),
        state.chats.len(),
        total_msgs,
        format_bytes(state.storage_info.total_bytes)
    );
    set_text(state.controls.edit_stor_info, &info);
    SendMessageW(
        state.controls.chk_stor_portable,
        BM_SETCHECK,
        if state.settings.portable_mode {
            BST_CHECKED as usize
        } else {
            BST_UNCHECKED as usize
        },
        0,
    );
}

unsafe fn show_view(hwnd: HWND, state: &AppWindowState) {
    let v = state.active_view;
    let c = &state.controls;

    // Bold active navigation button for crisp visual feedback
    set_font(
        c.btn_nav_chat,
        if v == ActiveView::Chat { state.font_bold } else { state.font_ui },
    );
    set_font(
        c.btn_nav_providers,
        if v == ActiveView::Providers { state.font_bold } else { state.font_ui },
    );
    set_font(
        c.btn_nav_agent,
        if v == ActiveView::Agent { state.font_bold } else { state.font_ui },
    );
    set_font(
        c.btn_nav_storage,
        if v == ActiveView::Storage { state.font_bold } else { state.font_ui },
    );

    let show_chat = if v == ActiveView::Chat { SW_SHOW } else { SW_HIDE };
    let show_prov = if v == ActiveView::Providers { SW_SHOW } else { SW_HIDE };
    let show_agent = if v == ActiveView::Agent { SW_SHOW } else { SW_HIDE };
    let show_stor = if v == ActiveView::Storage { SW_SHOW } else { SW_HIDE };

    for h in [
        c.btn_new_chat,
        c.btn_delete_chat,
        c.edit_search,
        c.list_chats,
        c.lbl_chat_header,
        c.btn_copy_last,
        c.edit_transcript,
        c.edit_composer,
        c.btn_send,
    ] {
        ShowWindow(h, show_chat);
    }

    for h in [
        c.list_providers,
        c.lbl_prov_title,
        c.lbl_prov_key,
        c.edit_prov_key,
        c.chk_show_key,
        c.lbl_prov_model,
        c.combo_prov_model,
        c.lbl_prov_custom,
        c.edit_prov_custom,
        c.lbl_prov_url,
        c.edit_prov_url,
        c.btn_prov_test,
        c.btn_prov_save,
        c.lbl_prov_status,
    ] {
        ShowWindow(h, show_prov);
    }

    for h in [
        c.lbl_agent_preset,
        c.combo_agent_preset,
        c.lbl_agent_prompt,
        c.edit_agent_prompt,
        c.lbl_agent_temp,
        c.edit_agent_temp,
        c.lbl_agent_maxtok,
        c.edit_agent_maxtok,
        c.lbl_agent_ctx,
        c.edit_agent_ctx,
        c.chk_lightweight,
        c.btn_agent_save,
        c.lbl_agent_status,
    ] {
        ShowWindow(h, show_agent);
    }

    for h in [
        c.edit_stor_info,
        c.chk_stor_portable,
        c.chk_stor_keys,
        c.btn_stor_export,
        c.btn_stor_import,
        c.btn_stor_clear,
        c.lbl_stor_status,
    ] {
        ShowWindow(h, show_stor);
    }

    relayout(hwnd, state);
}

unsafe fn place(hwnd: HWND, x: i32, y: i32, w: i32, h: i32) {
    MoveWindow(hwnd, x, y, w.max(10), h.max(10), TRUE);
}

unsafe fn relayout(hwnd: HWND, state: &AppWindowState) {
    let mut rc = RECT {
        left: 0,
        top: 0,
        right: 0,
        bottom: 0,
    };
    GetClientRect(hwnd, &mut rc);
    let width = (rc.right - rc.left).max(320);
    let height = (rc.bottom - rc.top).max(240);
    let d = state.dpi;
    let c = &state.controls;

    let pad = s_px(10, d);
    let top_h = s_px(32, d);
    let top_y = pad;

    // Top navigation bar
    let mut x = pad;
    let nav_widths = [s_px(70, d), s_px(165, d), s_px(85, d), s_px(175, d)];
    let nav_hwnds = [
        c.btn_nav_chat,
        c.btn_nav_providers,
        c.btn_nav_agent,
        c.btn_nav_storage,
    ];
    for (h, w) in nav_hwnds.into_iter().zip(nav_widths) {
        place(h, x, top_y, w, top_h);
        x += w + s_px(6, d);
    }

    let theme_w = s_px(105, d);
    let combo_w = s_px(175, d);
    place(c.btn_theme, width - pad - theme_w, top_y, theme_w, top_h);
    place(
        c.combo_quick_provider,
        width - pad - theme_w - s_px(8, d) - combo_w,
        top_y + s_px(2, d),
        combo_w,
        s_px(200, d),
    );

    let body_y = top_y + top_h + pad;
    let body_h = (height - body_y - pad).max(120);

    match state.active_view {
        ActiveView::Chat => {
            let side_w = s_px(230, d).min(width / 3);
            let btn_h = s_px(30, d);
            let half_w = (side_w - s_px(6, d)) / 2;

            place(c.btn_new_chat, pad, body_y, half_w + s_px(14, d), btn_h);
            place(
                c.btn_delete_chat,
                pad + half_w + s_px(20, d),
                body_y,
                half_w - s_px(14, d),
                btn_h,
            );

            let search_y = body_y + btn_h + s_px(8, d);
            let search_h = s_px(26, d);
            place(c.edit_search, pad, search_y, side_w, search_h);

            let list_y = search_y + search_h + s_px(8, d);
            let list_h = (height - list_y - pad).max(60);
            place(c.list_chats, pad, list_y, side_w, list_h);

            // Main chat column
            let main_x = pad + side_w + pad;
            let main_w = (width - main_x - pad).max(200);
            let hdr_h = s_px(24, d);
            let composer_h = s_px(76, d);
            let send_w = s_px(96, d);

            let copy_w = s_px(120, d);
            place(
                c.lbl_chat_header,
                main_x,
                body_y + s_px(3, d),
                (main_w - copy_w - s_px(8, d)).max(80),
                hdr_h,
            );
            place(
                c.btn_copy_last,
                main_x + main_w - copy_w,
                body_y,
                copy_w,
                s_px(26, d),
            );

            let trans_y = body_y + hdr_h + s_px(6, d);
            let trans_h = (height - trans_y - composer_h - pad - s_px(8, d)).max(80);
            place(c.edit_transcript, main_x, trans_y, main_w, trans_h);

            let comp_y = height - pad - composer_h;
            place(
                c.edit_composer,
                main_x,
                comp_y,
                main_w - send_w - s_px(8, d),
                composer_h,
            );
            place(c.btn_send, main_x + main_w - send_w, comp_y, send_w, composer_h);
        }
        ActiveView::Providers => {
            let list_w = s_px(220, d).min(width / 3);
            place(c.list_providers, pad, body_y, list_w, body_h);

            let fx = pad + list_w + s_px(18, d);
            let fw = (width - fx - pad).max(260).min(s_px(640, d));
            let mut y = body_y;
            let lbl_h = s_px(20, d);
            let inp_h = s_px(28, d);

            place(c.lbl_prov_title, fx, y, fw, s_px(26, d));
            y += s_px(34, d);

            place(c.lbl_prov_key, fx, y, fw, lbl_h);
            y += lbl_h + s_px(4, d);
            let show_w = s_px(95, d);
            place(c.edit_prov_key, fx, y, fw - show_w - s_px(8, d), inp_h);
            place(c.chk_show_key, fx + fw - show_w, y + s_px(2, d), show_w, inp_h);
            y += inp_h + s_px(14, d);

            let col_w = (fw - s_px(12, d)) / 2;
            place(c.lbl_prov_model, fx, y, col_w, lbl_h);
            place(c.lbl_prov_custom, fx + col_w + s_px(12, d), y, col_w, lbl_h);
            y += lbl_h + s_px(4, d);

            place(c.combo_prov_model, fx, y, col_w, s_px(200, d));
            place(c.edit_prov_custom, fx + col_w + s_px(12, d), y, col_w, inp_h);
            y += inp_h + s_px(14, d);

            place(c.lbl_prov_url, fx, y, fw, lbl_h);
            y += lbl_h + s_px(4, d);
            place(c.edit_prov_url, fx, y, fw, inp_h);
            y += inp_h + s_px(16, d);

            let btn_h = s_px(32, d);
            place(c.btn_prov_test, fx, y, s_px(145, d), btn_h);
            place(c.btn_prov_save, fx + s_px(155, d), y, s_px(185, d), btn_h);
            y += btn_h + s_px(12, d);

            place(c.lbl_prov_status, fx, y, fw, s_px(44, d));
        }
        ActiveView::Agent => {
            let fw = (width - pad * 2).max(280).min(s_px(680, d));
            let fx = pad;
            let mut y = body_y;
            let lbl_h = s_px(20, d);
            let inp_h = s_px(28, d);

            place(c.lbl_agent_preset, fx, y, fw, lbl_h);
            y += lbl_h + s_px(4, d);
            place(c.combo_agent_preset, fx, y, s_px(280, d), s_px(180, d));
            y += inp_h + s_px(14, d);

            place(c.lbl_agent_prompt, fx, y, fw, lbl_h);
            y += lbl_h + s_px(4, d);
            let prompt_h = s_px(110, d);
            place(c.edit_agent_prompt, fx, y, fw, prompt_h);
            y += prompt_h + s_px(14, d);

            let third_w = (fw - s_px(24, d)) / 3;
            place(c.lbl_agent_temp, fx, y, third_w, lbl_h);
            place(c.lbl_agent_maxtok, fx + third_w + s_px(12, d), y, third_w, lbl_h);
            place(c.lbl_agent_ctx, fx + (third_w + s_px(12, d)) * 2, y, third_w, lbl_h);
            y += lbl_h + s_px(4, d);

            place(c.edit_agent_temp, fx, y, third_w, inp_h);
            place(c.edit_agent_maxtok, fx + third_w + s_px(12, d), y, third_w, inp_h);
            place(c.edit_agent_ctx, fx + (third_w + s_px(12, d)) * 2, y, third_w, inp_h);
            y += inp_h + s_px(14, d);

            place(c.chk_lightweight, fx, y, fw, s_px(26, d));
            y += s_px(34, d);

            place(c.btn_agent_save, fx, y, s_px(175, d), s_px(32, d));
            y += s_px(42, d);

            place(c.lbl_agent_status, fx, y, fw, s_px(28, d));
        }
        ActiveView::Storage => {
            let fw = (width - pad * 2).max(280).min(s_px(680, d));
            let fx = pad;
            let mut y = body_y;

            let info_h = s_px(175, d);
            place(c.edit_stor_info, fx, y, fw, info_h);
            y += info_h + s_px(14, d);

            place(c.chk_stor_portable, fx, y, fw, s_px(26, d));
            y += s_px(30, d);

            place(c.chk_stor_keys, fx, y, fw, s_px(26, d));
            y += s_px(36, d);

            let btn_h = s_px(32, d);
            place(c.btn_stor_export, fx, y, s_px(170, d), btn_h);
            place(c.btn_stor_import, fx + s_px(180, d), y, s_px(170, d), btn_h);
            place(c.btn_stor_clear, fx + s_px(360, d), y, s_px(135, d), btn_h);
            y += btn_h + s_px(14, d);

            place(c.lbl_stor_status, fx, y, fw, s_px(36, d));
        }
    }
}

unsafe fn open_json_dialog(owner: HWND, save: bool) -> Option<PathBuf> {
    let mut file_buf = vec![0u16; 512];
    if save {
        let default_name = to_wide("kite-agent-respaldo.json");
        let n = default_name.len().min(file_buf.len());
        file_buf[..n].copy_from_slice(&default_name[..n]);
    }
    let filter = to_wide("Archivos JSON (*.json)\0*.json\0Todos los archivos (*.*)\0*.*\0");
    let def_ext = to_wide("json");

    let mut ofn: OPENFILENAMEW = std::mem::zeroed();
    ofn.lStructSize = std::mem::size_of::<OPENFILENAMEW>() as u32;
    ofn.hwndOwner = owner;
    ofn.lpstrFilter = filter.as_ptr();
    ofn.lpstrFile = file_buf.as_mut_ptr();
    ofn.nMaxFile = file_buf.len() as u32;
    ofn.lpstrDefExt = def_ext.as_ptr();
    ofn.Flags = if save {
        OFN_PATHMUSTEXIST | OFN_OVERWRITEPROMPT | OFN_NOCHANGEDIR
    } else {
        OFN_FILEMUSTEXIST | OFN_PATHMUSTEXIST | OFN_NOCHANGEDIR
    };

    let ok = if save {
        GetSaveFileNameW(&mut ofn)
    } else {
        GetOpenFileNameW(&mut ofn)
    };

    if ok == 0 {
        return None;
    }

    let end = file_buf.iter().position(|&c| c == 0).unwrap_or(file_buf.len());
    let path_str = String::from_utf16_lossy(&file_buf[..end]);
    if path_str.is_empty() {
        None
    } else {
        Some(PathBuf::from(path_str))
    }
}

unsafe fn trigger_send_chat(hwnd: HWND, state: &mut AppWindowState) {
    if state.is_sending {
        return;
    }

    let prompt = get_text(state.controls.edit_composer);
    let trimmed = prompt.trim().to_string();
    if trimmed.is_empty() {
        return;
    }

    let provider = state.settings.active_provider;
    let config = state.settings.active_config();
    if !config.is_configured(provider) {
        let msg = to_wide(&format!(
            "Falta tu API key de {}.\nConfigúrala en \"Proveedores / API Keys\".",
            provider.display_name()
        ));
        let title = to_wide("API Key requerida");
        MessageBoxW(hwnd, msg.as_ptr(), title.as_ptr(), MB_OK | MB_ICONINFORMATION);
        state.active_view = ActiveView::Providers;
        show_view(hwnd, state);
        return;
    }

    let model = config.effective_model(provider);
    if state.chats.is_empty() {
        state.chats.push(create_new_chat(provider, &model));
        state.active_chat_index = 0;
    }

    let chat_id = {
        let chat = &mut state.chats[state.active_chat_index];
        if chat.messages.is_empty() {
            chat.title = derive_chat_title(&trimmed);
        }
        chat.provider_id = provider;
        chat.model = model.clone();
        chat.updated_at = now_millis();
        chat.messages.push(ChatMessage {
            id: create_id("msg"),
            role: MessageRole::User,
            content: trimmed,
            created_at: now_millis(),
            provider_id: None,
            model: None,
            usage: None,
            error: false,
        });
        chat.id.clone()
    };

    set_text(state.controls.edit_composer, "");
    if let Ok(info) = save_chats(&state.chats, state.settings.portable_mode) {
        state.storage_info = info;
    }

    state.is_sending = true;
    EnableWindow(state.controls.btn_send, FALSE);
    set_text(state.controls.btn_send, "Enviando...");
    refresh_chat_list(state);
    refresh_active_transcript(state);

    let ctx_msgs = slice_context_window(
        &state.chats[state.active_chat_index].messages,
        state.settings.max_context_messages,
    );
    let sys_prompt = state.settings.system_prompt.clone();
    let temp = state.settings.temperature;
    let max_tok = state.settings.max_tokens;
    let agent = state.http_agent.clone();
    let hwnd_raw = hwnd as usize;

    std::thread::spawn(move || {
        let res = send_request(
            &agent,
            provider,
            &config,
            &ctx_msgs,
            &sys_prompt,
            temp,
            max_tok,
        );
        let payload = Box::new(AsyncAgentResult {
            chat_id,
            provider,
            model,
            result: res,
        });
        PostMessageW(
            hwnd_raw as HWND,
            WM_APP_AGENT_REPLY,
            0,
            Box::into_raw(payload) as LPARAM,
        );
    });
}

unsafe fn trigger_test_provider(hwnd: HWND, state: &mut AppWindowState) {
    if state.is_testing {
        return;
    }
    let p = state.selected_provider_in_tab;
    sync_provider_draft_from_form(state, p);
    let config = state
        .draft_providers
        .get(&p)
        .cloned()
        .unwrap_or_else(|| ProviderConfig::default_for(p));

    if p.requires_api_key() && config.api_key.trim().is_empty() {
        set_text(
            state.controls.lbl_prov_status,
            "Ingresa primero tu API key para probar la conexión.",
        );
        return;
    }

    state.is_testing = true;
    EnableWindow(state.controls.btn_prov_test, FALSE);
    set_text(state.controls.lbl_prov_status, "Probando conexión...");

    let agent = state.http_agent.clone();
    let hwnd_raw = hwnd as usize;

    std::thread::spawn(move || {
        let ping_msg = vec![ChatMessage {
            id: "ping".into(),
            role: MessageRole::User,
            content: "Responde únicamente: OK".into(),
            created_at: now_millis(),
            provider_id: None,
            model: None,
            usage: None,
            error: false,
        }];
        let t0 = std::time::Instant::now();
        let res = send_request(&agent, p, &config, &ping_msg, "Sé breve.", 0.0, 32).map(|r| {
            let ms = t0.elapsed().as_millis();
            format!(
                "Conexión exitosa en {} ms. Respuesta: {}",
                ms,
                r.content.chars().take(60).collect::<String>()
            )
        });
        let payload = Box::new(AsyncTestResult { result: res });
        PostMessageW(
            hwnd_raw as HWND,
            WM_APP_TEST_REPLY,
            0,
            Box::into_raw(payload) as LPARAM,
        );
    });
}

unsafe extern "system" fn main_wndproc(
    hwnd: HWND,
    umsg: u32,
    wparam: WPARAM,
    lparam: LPARAM,
) -> LRESULT {
    if umsg == WM_CREATE {
        let cs = &*(lparam as *const CREATESTRUCTW);
        let state_ptr = cs.lpCreateParams as *mut AppWindowState;
        SetWindowLongPtrW(hwnd, GWLP_USERDATA, state_ptr as isize);

        let state = &mut *state_ptr;
        let dpi = query_dpi(hwnd);
        state.dpi = dpi;
        state.font_ui = create_app_font("Segoe UI", 9, FW_NORMAL as i32, dpi);
        state.font_bold = create_app_font("Segoe UI", 10, FW_SEMIBOLD as i32, dpi);
        state.font_mono = create_app_font("Consolas", 9, FW_NORMAL as i32, dpi);

        let hinst = GetModuleHandleW(ptr::null());
        let f = state.font_ui;
        let fb = state.font_bold;
        let fm = state.font_mono;

        // Top nav
        state.controls.btn_nav_chat = make_child(hwnd, hinst, "BUTTON", "Chat", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_NAV_CHAT, f);
        state.controls.btn_nav_providers = make_child(hwnd, hinst, "BUTTON", "Proveedores / API Keys", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_NAV_PROVIDERS, f);
        state.controls.btn_nav_agent = make_child(hwnd, hinst, "BUTTON", "Agente", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_NAV_AGENT, f);
        state.controls.btn_nav_storage = make_child(hwnd, hinst, "BUTTON", "Zero-Install / Respaldo", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_NAV_STORAGE, f);
        state.controls.combo_quick_provider = make_child(hwnd, hinst, "COMBOBOX", "", 0, CBS_DROPDOWNLIST as u32 | WS_TABSTOP | WS_VSCROLL, ID_QUICK_PROVIDER, f);
        state.controls.btn_theme = make_child(
            hwnd,
            hinst,
            "BUTTON",
            if state.settings.dark_theme { "Tema Claro" } else { "Tema Oscuro" },
            0,
            BS_PUSHBUTTON as u32 | WS_TABSTOP,
            ID_THEME_BTN,
            f,
        );

        // Chat view
        state.controls.btn_new_chat = make_child(hwnd, hinst, "BUTTON", "+ Nuevo chat", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_NEW_CHAT, f);
        state.controls.btn_delete_chat = make_child(hwnd, hinst, "BUTTON", "Eliminar", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_DELETE_CHAT, f);
        state.controls.edit_search = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | WS_TABSTOP, ID_SEARCH_EDIT, f);
        state.controls.list_chats = make_child(hwnd, hinst, "LISTBOX", "", WS_EX_CLIENTEDGE, LBS_NOTIFY as u32 | LBS_NOINTEGRALHEIGHT as u32 | WS_VSCROLL | WS_TABSTOP, ID_CHAT_LIST, f);
        state.controls.lbl_chat_header = make_child(hwnd, hinst, "STATIC", "", 0, SS_LEFT as u32, ID_CHAT_HEADER, fb);
        state.controls.btn_copy_last = make_child(hwnd, hinst, "BUTTON", "Copiar respuesta", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_COPY_LAST, f);
        state.controls.edit_transcript = make_child(
            hwnd,
            hinst,
            "EDIT",
            "",
            WS_EX_CLIENTEDGE,
            ES_MULTILINE as u32 | ES_AUTOVSCROLL as u32 | ES_READONLY as u32 | WS_VSCROLL | WS_TABSTOP,
            ID_CHAT_TRANSCRIPT,
            f,
        );
        // Allow up to 4 MB of rendered text in transcript control
        SendMessageW(state.controls.edit_transcript, EM_LIMITTEXT, 4 * 1024 * 1024, 0);
        SetWindowSubclass(
            state.controls.edit_transcript,
            Some(select_all_subclass_proc),
            2,
            0,
        );

        state.controls.edit_composer = make_child(
            hwnd,
            hinst,
            "EDIT",
            "",
            WS_EX_CLIENTEDGE,
            ES_MULTILINE as u32 | ES_AUTOVSCROLL as u32 | WS_VSCROLL | WS_TABSTOP,
            ID_CHAT_COMPOSER,
            f,
        );
        SetWindowSubclass(
            state.controls.edit_composer,
            Some(composer_subclass_proc),
            1,
            hwnd as usize,
        );
        state.controls.btn_send = make_child(hwnd, hinst, "BUTTON", "Enviar", 0, BS_DEFPUSHBUTTON as u32 | WS_TABSTOP, ID_SEND_BTN, fb);

        // Providers view
        state.controls.list_providers = make_child(hwnd, hinst, "LISTBOX", "", WS_EX_CLIENTEDGE, LBS_NOTIFY as u32 | LBS_NOINTEGRALHEIGHT as u32 | WS_VSCROLL | WS_TABSTOP, ID_PROV_LIST, f);
        state.controls.lbl_prov_title = make_child(hwnd, hinst, "STATIC", "", 0, SS_LEFT as u32, 0, fb);
        state.controls.lbl_prov_key = make_child(hwnd, hinst, "STATIC", "API Key:", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_prov_key = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | ES_PASSWORD as u32 | WS_TABSTOP, ID_PROV_APIKEY, fm);
        state.controls.chk_show_key = make_child(hwnd, hinst, "BUTTON", "Mostrar", 0, BS_AUTOCHECKBOX as u32 | WS_TABSTOP, ID_PROV_SHOWKEY, f);
        state.controls.lbl_prov_model = make_child(hwnd, hinst, "STATIC", "Modelo predefinido:", 0, SS_LEFT as u32, 0, f);
        state.controls.combo_prov_model = make_child(hwnd, hinst, "COMBOBOX", "", 0, CBS_DROPDOWNLIST as u32 | WS_VSCROLL | WS_TABSTOP, ID_PROV_MODEL_COMBO, f);
        state.controls.lbl_prov_custom = make_child(hwnd, hinst, "STATIC", "Modelo personalizado (opcional):", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_prov_custom = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | WS_TABSTOP, ID_PROV_CUSTOM_MODEL, fm);
        state.controls.lbl_prov_url = make_child(hwnd, hinst, "STATIC", "URL base del endpoint:", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_prov_url = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | WS_TABSTOP, ID_PROV_BASEURL, fm);
        state.controls.btn_prov_test = make_child(hwnd, hinst, "BUTTON", "Probar conexión", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_PROV_TEST_BTN, f);
        state.controls.btn_prov_save = make_child(hwnd, hinst, "BUTTON", "Guardar y usar proveedor", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_PROV_SAVE_BTN, fb);
        state.controls.lbl_prov_status = make_child(hwnd, hinst, "STATIC", "", 0, SS_LEFT as u32, ID_PROV_STATUS, f);

        // Agent view
        state.controls.lbl_agent_preset = make_child(hwnd, hinst, "STATIC", "Perfil del agente:", 0, SS_LEFT as u32, 0, f);
        state.controls.combo_agent_preset = make_child(hwnd, hinst, "COMBOBOX", "", 0, CBS_DROPDOWNLIST as u32 | WS_VSCROLL | WS_TABSTOP, ID_AGENT_PRESET, f);
        state.controls.lbl_agent_prompt = make_child(hwnd, hinst, "STATIC", "Instrucciones del sistema (System Prompt):", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_agent_prompt = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_MULTILINE as u32 | ES_AUTOVSCROLL as u32 | WS_VSCROLL | WS_TABSTOP, ID_AGENT_PROMPT, f);
        SetWindowSubclass(
            state.controls.edit_agent_prompt,
            Some(select_all_subclass_proc),
            3,
            0,
        );
        state.controls.lbl_agent_temp = make_child(hwnd, hinst, "STATIC", "Temperatura (0.0 - 2.0):", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_agent_temp = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | WS_TABSTOP, ID_AGENT_TEMP, fm);
        state.controls.lbl_agent_maxtok = make_child(hwnd, hinst, "STATIC", "Máx. tokens respuesta:", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_agent_maxtok = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | WS_TABSTOP, ID_AGENT_MAXTOK, fm);
        state.controls.lbl_agent_ctx = make_child(hwnd, hinst, "STATIC", "Mensajes de contexto:", 0, SS_LEFT as u32, 0, f);
        state.controls.edit_agent_ctx = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_AUTOHSCROLL as u32 | WS_TABSTOP, ID_AGENT_CONTEXT, fm);
        state.controls.chk_lightweight = make_child(hwnd, hinst, "BUTTON", "Modo Ultra Ligero (limita historial renderizado a los últimos 40 mensajes)", 0, BS_AUTOCHECKBOX as u32 | WS_TABSTOP, ID_AGENT_LIGHTWEIGHT, f);
        state.controls.btn_agent_save = make_child(hwnd, hinst, "BUTTON", "Guardar configuración", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_AGENT_SAVE_BTN, fb);
        state.controls.lbl_agent_status = make_child(hwnd, hinst, "STATIC", "", 0, SS_LEFT as u32, ID_AGENT_STATUS, f);

        // Storage view
        state.controls.edit_stor_info = make_child(hwnd, hinst, "EDIT", "", WS_EX_CLIENTEDGE, ES_MULTILINE as u32 | ES_READONLY as u32 | WS_VSCROLL, ID_STOR_INFO, fm);
        state.controls.chk_stor_portable = make_child(hwnd, hinst, "BUTTON", "Preferir carpeta portable Zero-Install (./kite-data/ junto al .exe)", 0, BS_AUTOCHECKBOX as u32 | WS_TABSTOP, ID_STOR_PORTABLE, f);
        state.controls.chk_stor_keys = make_child(hwnd, hinst, "BUTTON", "Incluir API keys al exportar respaldo JSON (desactivado por seguridad)", 0, BS_AUTOCHECKBOX as u32 | WS_TABSTOP, ID_STOR_INCLUDE_KEYS, f);
        state.controls.btn_stor_export = make_child(hwnd, hinst, "BUTTON", "Exportar respaldo (.json)", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_STOR_EXPORT, fb);
        state.controls.btn_stor_import = make_child(hwnd, hinst, "BUTTON", "Importar respaldo (.json)", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_STOR_IMPORT, f);
        state.controls.btn_stor_clear = make_child(hwnd, hinst, "BUTTON", "Borrar historial", 0, BS_PUSHBUTTON as u32 | WS_TABSTOP, ID_STOR_CLEAR, f);
        state.controls.lbl_stor_status = make_child(hwnd, hinst, "STATIC", "", 0, SS_LEFT as u32, ID_STOR_STATUS, f);

        // Populate initial data
        populate_quick_provider_combo(state);
        refresh_chat_list(state);
        refresh_active_transcript(state);
        refresh_providers_list(state);
        load_provider_into_form(state, state.selected_provider_in_tab);
        load_agent_into_form(state);
        refresh_storage_panel(state);
        show_view(hwnd, state);
        SetFocus(state.controls.edit_composer);
        return 0;
    }

    let state_ptr = GetWindowLongPtrW(hwnd, GWLP_USERDATA) as *mut AppWindowState;
    if state_ptr.is_null() {
        return DefWindowProcW(hwnd, umsg, wparam, lparam);
    }
    let state = &mut *state_ptr;

    match umsg {
        WM_GETMINMAXINFO => {
            let mmi = &mut *(lparam as *mut MINMAXINFO);
            mmi.ptMinTrackSize.x = s_px(640, state.dpi);
            mmi.ptMinTrackSize.y = s_px(460, state.dpi);
            0
        }
        WM_SIZE => {
            relayout(hwnd, state);
            0
        }
        WM_ERASEBKGND => {
            let hdc = wparam as HDC;
            let mut rc = RECT { left: 0, top: 0, right: 0, bottom: 0 };
            GetClientRect(hwnd, &mut rc);
            FillRect(hdc, &rc, state.palette.brush_window);
            1
        }
        WM_CTLCOLORSTATIC | WM_CTLCOLORBTN => {
            let hdc = wparam as HDC;
            let ctrl = lparam as HWND;
            SetTextColor(hdc, state.palette.text_primary);
            if ctrl == state.controls.edit_transcript || ctrl == state.controls.edit_stor_info {
                SetBkMode(hdc, OPAQUE as i32);
                SetBkColor(hdc, state.palette.bg_surface);
                state.palette.brush_surface as LRESULT
            } else {
                SetBkMode(hdc, TRANSPARENT as i32);
                state.palette.brush_window as LRESULT
            }
        }
        WM_CTLCOLOREDIT | WM_CTLCOLORLISTBOX => {
            let hdc = wparam as HDC;
            SetTextColor(hdc, state.palette.text_primary);
            SetBkMode(hdc, OPAQUE as i32);
            SetBkColor(hdc, state.palette.bg_surface);
            state.palette.brush_surface as LRESULT
        }
        WM_APP_SEND_MESSAGE => {
            trigger_send_chat(hwnd, state);
            0
        }
        WM_APP_AGENT_REPLY => {
            let payload = Box::from_raw(lparam as *mut AsyncAgentResult);
            state.is_sending = false;
            EnableWindow(state.controls.btn_send, TRUE);
            set_text(state.controls.btn_send, "Enviar");

            if let Some(chat) = state.chats.iter_mut().find(|c| c.id == payload.chat_id) {
                chat.updated_at = now_millis();
                match payload.result {
                    Ok(reply) => {
                        chat.messages.push(ChatMessage {
                            id: create_id("msg"),
                            role: MessageRole::Assistant,
                            content: reply.content,
                            created_at: now_millis(),
                            provider_id: Some(payload.provider),
                            model: Some(payload.model),
                            usage: reply.usage,
                            error: false,
                        });
                    }
                    Err(err_text) => {
                        chat.messages.push(ChatMessage {
                            id: create_id("err"),
                            role: MessageRole::Assistant,
                            content: err_text,
                            created_at: now_millis(),
                            provider_id: Some(payload.provider),
                            model: Some(payload.model),
                            usage: None,
                            error: true,
                        });
                    }
                }
            }

            if let Ok(info) = save_chats(&state.chats, state.settings.portable_mode) {
                state.storage_info = info;
            }
            refresh_chat_list(state);
            refresh_active_transcript(state);
            0
        }
        WM_APP_TEST_REPLY => {
            let payload = Box::from_raw(lparam as *mut AsyncTestResult);
            state.is_testing = false;
            EnableWindow(state.controls.btn_prov_test, TRUE);
            match payload.result {
                Ok(msg) => set_text(state.controls.lbl_prov_status, &msg),
                Err(err) => set_text(state.controls.lbl_prov_status, &err),
            }
            0
        }
        WM_COMMAND => {
            let id = (wparam & 0xFFFF) as u16;
            let code = ((wparam >> 16) & 0xFFFF) as u16;

            match (id, code as u32) {
                (ID_NAV_CHAT, BN_CLICKED) => {
                    state.active_view = ActiveView::Chat;
                    refresh_active_transcript(state);
                    show_view(hwnd, state);
                }
                (ID_NAV_PROVIDERS, BN_CLICKED) => {
                    state.active_view = ActiveView::Providers;
                    set_text(state.controls.lbl_prov_status, "");
                    refresh_providers_list(state);
                    load_provider_into_form(state, state.selected_provider_in_tab);
                    show_view(hwnd, state);
                }
                (ID_NAV_AGENT, BN_CLICKED) => {
                    state.active_view = ActiveView::Agent;
                    set_text(state.controls.lbl_agent_status, "");
                    load_agent_into_form(state);
                    show_view(hwnd, state);
                }
                (ID_NAV_STORAGE, BN_CLICKED) => {
                    state.active_view = ActiveView::Storage;
                    set_text(state.controls.lbl_stor_status, "");
                    refresh_storage_panel(state);
                    show_view(hwnd, state);
                }
                (ID_THEME_BTN, BN_CLICKED) => {
                    state.settings.dark_theme = !state.settings.dark_theme;
                    state.palette.dispose();
                    state.palette = ThemePalette::new(state.settings.dark_theme);
                    set_text(
                        state.controls.btn_theme,
                        if state.settings.dark_theme {
                            "Tema Claro"
                        } else {
                            "Tema Oscuro"
                        },
                    );
                    if let Ok(info) = save_settings(&state.settings) {
                        state.storage_info = info;
                    }
                    InvalidateRect(hwnd, ptr::null(), TRUE);
                    UpdateWindow(hwnd);
                }
                (ID_QUICK_PROVIDER, CBN_SELCHANGE) => {
                    let sel = SendMessageW(state.controls.combo_quick_provider, CB_GETCURSEL, 0, 0);
                    if sel >= 0 {
                        state.settings.active_provider = ProviderId::from_index(sel as usize);
                        if let Ok(info) = save_settings(&state.settings) {
                            state.storage_info = info;
                        }
                        refresh_active_transcript(state);
                    }
                }
                (ID_NEW_CHAT, BN_CLICKED) => {
                    let p = state.settings.active_provider;
                    let m = state.settings.active_config().effective_model(p);
                    state.chats.insert(0, create_new_chat(p, &m));
                    state.active_chat_index = 0;
                    set_text(state.controls.edit_search, "");
                    if let Ok(info) = save_chats(&state.chats, state.settings.portable_mode) {
                        state.storage_info = info;
                    }
                    refresh_chat_list(state);
                    refresh_active_transcript(state);
                    SetFocus(state.controls.edit_composer);
                }
                (ID_DELETE_CHAT, BN_CLICKED) => {
                    if !state.chats.is_empty() {
                        state.chats.remove(state.active_chat_index);
                        if state.chats.is_empty() {
                            let p = state.settings.active_provider;
                            let m = state.settings.active_config().effective_model(p);
                            state.chats.push(create_new_chat(p, &m));
                        }
                        state.active_chat_index = 0;
                        if let Ok(info) = save_chats(&state.chats, state.settings.portable_mode) {
                            state.storage_info = info;
                        }
                        refresh_chat_list(state);
                        refresh_active_transcript(state);
                    }
                }
                (ID_SEARCH_EDIT, EN_CHANGE) => {
                    refresh_chat_list(state);
                }
                (ID_CHAT_LIST, LBN_SELCHANGE) => {
                    let sel = SendMessageW(state.controls.list_chats, LB_GETCURSEL, 0, 0);
                    if sel >= 0 {
                        if let Some(&real_idx) = state.filtered_indices.get(sel as usize) {
                            state.active_chat_index = real_idx;
                            refresh_active_transcript(state);
                        }
                    }
                }
                (ID_SEND_BTN, BN_CLICKED) => {
                    trigger_send_chat(hwnd, state);
                }
                (ID_COPY_LAST, BN_CLICKED) => {
                    if let Some(chat) = state.chats.get(state.active_chat_index) {
                        if let Some(last_assistant) = chat
                            .messages
                            .iter()
                            .rev()
                            .find(|m| m.role == MessageRole::Assistant && !m.error)
                        {
                            if copy_text_to_clipboard(hwnd, &last_assistant.content) {
                                set_text(state.controls.btn_copy_last, "Copiado");
                            }
                        }
                    }
                }
                (ID_PROV_LIST, LBN_SELCHANGE) => {
                    let prev = state.selected_provider_in_tab;
                    sync_provider_draft_from_form(state, prev);
                    let sel = SendMessageW(state.controls.list_providers, LB_GETCURSEL, 0, 0);
                    if sel >= 0 {
                        let next_p = ProviderId::from_index(sel as usize);
                        state.selected_provider_in_tab = next_p;
                        set_text(state.controls.lbl_prov_status, "");
                        load_provider_into_form(state, next_p);
                    }
                }
                (ID_PROV_SHOWKEY, BN_CLICKED) => {
                    let checked = SendMessageW(state.controls.chk_show_key, BM_GETCHECK, 0, 0)
                        == BST_CHECKED as isize;
                    SendMessageW(
                        state.controls.edit_prov_key,
                        EM_SETPASSWORDCHAR,
                        if checked { 0 } else { '*' as usize },
                        0,
                    );
                    InvalidateRect(state.controls.edit_prov_key, ptr::null(), TRUE);
                }
                (ID_PROV_TEST_BTN, BN_CLICKED) => {
                    trigger_test_provider(hwnd, state);
                }
                (ID_PROV_SAVE_BTN, BN_CLICKED) => {
                    let p = state.selected_provider_in_tab;
                    sync_provider_draft_from_form(state, p);
                    state.settings.active_provider = p;
                    state.settings.providers = state.draft_providers.clone();
                    match save_settings(&state.settings) {
                        Ok(info) => {
                            state.storage_info = info;
                            populate_quick_provider_combo(state);
                            refresh_providers_list(state);
                            load_provider_into_form(state, p);
                            set_text(
                                state.controls.lbl_prov_status,
                                &format!("{} guardado y activado en almacenamiento local.", p.display_name()),
                            );
                        }
                        Err(e) => set_text(state.controls.lbl_prov_status, &e),
                    }
                }
                (ID_AGENT_PRESET, CBN_SELCHANGE) => {
                    let sel = SendMessageW(state.controls.combo_agent_preset, CB_GETCURSEL, 0, 0);
                    if sel >= 0 && (sel as usize) < AGENT_PRESETS.len() {
                        set_text(
                            state.controls.edit_agent_prompt,
                            AGENT_PRESETS[sel as usize].1,
                        );
                    }
                }
                (ID_AGENT_SAVE_BTN, BN_CLICKED) => {
                    let preset_sel =
                        SendMessageW(state.controls.combo_agent_preset, CB_GETCURSEL, 0, 0);
                    state.settings.agent_preset_index =
                        if preset_sel >= 0 { preset_sel as usize } else { 0 };
                    let prompt = get_text(state.controls.edit_agent_prompt);
                    if !prompt.trim().is_empty() {
                        state.settings.system_prompt = prompt;
                    }
                    if let Ok(t) = get_text(state.controls.edit_agent_temp).trim().parse::<f32>() {
                        state.settings.temperature = t.clamp(0.0, 2.0);
                    }
                    if let Ok(mt) = get_text(state.controls.edit_agent_maxtok).trim().parse::<u32>() {
                        state.settings.max_tokens = mt.clamp(128, 32768);
                    }
                    if let Ok(cx) = get_text(state.controls.edit_agent_ctx).trim().parse::<usize>() {
                        state.settings.max_context_messages = cx.clamp(2, 100);
                    }
                    state.settings.lightweight_mode =
                        SendMessageW(state.controls.chk_lightweight, BM_GETCHECK, 0, 0)
                            == BST_CHECKED as isize;

                    match save_settings(&state.settings) {
                        Ok(info) => {
                            state.storage_info = info;
                            set_text(
                                state.controls.lbl_agent_status,
                                "Configuración del agente guardada en disco.",
                            );
                        }
                        Err(e) => set_text(state.controls.lbl_agent_status, &e),
                    }
                }
                (ID_STOR_PORTABLE, BN_CLICKED) => {
                    state.settings.portable_mode =
                        SendMessageW(state.controls.chk_stor_portable, BM_GETCHECK, 0, 0)
                            == BST_CHECKED as isize;
                    if let Ok(info) = save_settings(&state.settings) {
                        state.storage_info = info;
                        let _ = save_chats(&state.chats, state.settings.portable_mode);
                    }
                    refresh_storage_panel(state);
                    set_text(
                        state.controls.lbl_stor_status,
                        "Preferencia de carpeta portable actualizada.",
                    );
                }
                (ID_STOR_EXPORT, BN_CLICKED) => {
                    if let Some(path) = open_json_dialog(hwnd, true) {
                        let include_keys =
                            SendMessageW(state.controls.chk_stor_keys, BM_GETCHECK, 0, 0)
                                == BST_CHECKED as isize;
                        match export_backup(&path, &state.chats, &state.settings, include_keys) {
                            Ok(()) => set_text(
                                state.controls.lbl_stor_status,
                                "Respaldo JSON exportado correctamente.",
                            ),
                            Err(e) => set_text(state.controls.lbl_stor_status, &e),
                        }
                    }
                }
                (ID_STOR_IMPORT, BN_CLICKED) => {
                    if let Some(path) = open_json_dialog(hwnd, false) {
                        match import_backup(&path, &state.chats) {
                            Ok((merged, imported_settings)) => {
                                state.chats = merged;
                                if state.chats.is_empty() {
                                    let p = state.settings.active_provider;
                                    let m = state.settings.active_config().effective_model(p);
                                    state.chats.push(create_new_chat(p, &m));
                                }
                                state.active_chat_index = 0;

                                if let Some(mut s) = imported_settings {
                                    for p in ProviderId::ALL {
                                        let has_imported_key = s
                                            .providers
                                            .get(&p)
                                            .map(|c| !c.api_key.is_empty())
                                            .unwrap_or(false);
                                        if !has_imported_key {
                                            if let Some(existing_cfg) = state.settings.providers.get(&p) {
                                                if let Some(target_cfg) = s.providers.get_mut(&p) {
                                                    target_cfg.api_key = existing_cfg.api_key.clone();
                                                }
                                            }
                                        }
                                    }
                                    s.ensure_all_providers();
                                    state.settings = s;
                                    state.draft_providers = state.settings.providers.clone();
                                    let _ = save_settings(&state.settings);
                                }
                                if let Ok(info) =
                                    save_chats(&state.chats, state.settings.portable_mode)
                                {
                                    state.storage_info = info;
                                }
                                populate_quick_provider_combo(state);
                                refresh_chat_list(state);
                                refresh_active_transcript(state);
                                refresh_storage_panel(state);
                                set_text(
                                    state.controls.lbl_stor_status,
                                    "Respaldo importado y fusionado con tu historial.",
                                );
                            }
                            Err(e) => set_text(state.controls.lbl_stor_status, &e),
                        }
                    }
                }
                (ID_STOR_CLEAR, BN_CLICKED) => {
                    let msg = to_wide("¿Deseas borrar todas las conversaciones guardadas?\nTus API keys se conservarán.");
                    let title = to_wide("Confirmar borrado");
                    let answer = MessageBoxW(
                        hwnd,
                        msg.as_ptr(),
                        title.as_ptr(),
                        MB_YESNO | MB_ICONWARNING,
                    );
                    if answer == IDYES {
                        let p = state.settings.active_provider;
                        let m = state.settings.active_config().effective_model(p);
                        state.chats = vec![create_new_chat(p, &m)];
                        state.active_chat_index = 0;
                        if let Ok(info) = save_chats(&state.chats, state.settings.portable_mode) {
                            state.storage_info = info;
                        }
                        refresh_chat_list(state);
                        refresh_active_transcript(state);
                        refresh_storage_panel(state);
                        set_text(state.controls.lbl_stor_status, "Historial local eliminado.");
                    }
                }
                _ => {}
            }
            0
        }
        WM_DESTROY => {
            if !state.controls.edit_composer.is_null() {
                RemoveWindowSubclass(
                    state.controls.edit_composer,
                    Some(composer_subclass_proc),
                    1,
                );
            }
            if !state.controls.edit_transcript.is_null() {
                RemoveWindowSubclass(
                    state.controls.edit_transcript,
                    Some(select_all_subclass_proc),
                    2,
                );
            }
            if !state.controls.edit_agent_prompt.is_null() {
                RemoveWindowSubclass(
                    state.controls.edit_agent_prompt,
                    Some(select_all_subclass_proc),
                    3,
                );
            }
            if !state.font_ui.is_null() {
                DeleteObject(state.font_ui as *mut c_void);
            }
            if !state.font_bold.is_null() {
                DeleteObject(state.font_bold as *mut c_void);
            }
            if !state.font_mono.is_null() {
                DeleteObject(state.font_mono as *mut c_void);
            }
            state.palette.dispose();
            let boxed = Box::from_raw(state_ptr);
            drop(boxed);
            SetWindowLongPtrW(hwnd, GWLP_USERDATA, 0);
            PostQuitMessage(0);
            0
        }
        _ => DefWindowProcW(hwnd, umsg, wparam, lparam),
    }
}

pub fn run_native_app() {
    unsafe {
        enable_dpi_awareness();

        let icc = INITCOMMONCONTROLSEX {
            dwSize: std::mem::size_of::<INITCOMMONCONTROLSEX>() as u32,
            dwICC: ICC_STANDARD_CLASSES | ICC_WIN95_CLASSES,
        };
        InitCommonControlsEx(&icc);

        let (mut chats, settings, storage_info) = load_workspace();
        if chats.is_empty() {
            let p = settings.active_provider;
            let m = settings.active_config().effective_model(p);
            chats.push(create_new_chat(p, &m));
        }

        let palette = ThemePalette::new(settings.dark_theme);
        let draft_providers = settings.providers.clone();
        let selected_provider_in_tab = settings.active_provider;

        let state = Box::new(AppWindowState {
            http_agent: create_shared_http_agent(),
            chats,
            filtered_indices: Vec::new(),
            active_chat_index: 0,
            settings,
            storage_info,
            active_view: ActiveView::Chat,
            selected_provider_in_tab,
            draft_providers,
            is_sending: false,
            is_testing: false,
            dpi: 96,
            font_ui: ptr::null_mut(),
            font_bold: ptr::null_mut(),
            font_mono: ptr::null_mut(),
            palette,
            controls: Controls::default(),
        });

        let hinst = GetModuleHandleW(ptr::null());
        let class_name = to_wide("KiteAgentWin32Class");
        let wc = WNDCLASSEXW {
            cbSize: std::mem::size_of::<WNDCLASSEXW>() as u32,
            style: 0,
            lpfnWndProc: Some(main_wndproc),
            cbClsExtra: 0,
            cbWndExtra: 0,
            hInstance: hinst,
            hIcon: ptr::null_mut(),
            hCursor: LoadCursorW(ptr::null_mut(), IDC_ARROW),
            hbrBackground: ptr::null_mut(),
            lpszMenuName: ptr::null(),
            lpszClassName: class_name.as_ptr(),
            hIconSm: ptr::null_mut(),
        };

        if RegisterClassExW(&wc) == 0 {
            let err = to_wide("No se pudo registrar la ventana nativa de Windows.");
            let title = to_wide("Error de inicio");
            MessageBoxW(ptr::null_mut(), err.as_ptr(), title.as_ptr(), MB_OK | MB_ICONERROR);
            return;
        }

        let title = to_wide("Kite Agent — Agente IA Nativo (Sin WebView)");
        let state_raw = Box::into_raw(state);
        let hwnd = CreateWindowExW(
            0,
            class_name.as_ptr(),
            title.as_ptr(),
            WS_OVERLAPPEDWINDOW | WS_VISIBLE,
            CW_USEDEFAULT,
            CW_USEDEFAULT,
            1020,
            680,
            ptr::null_mut(),
            ptr::null_mut(),
            hinst,
            state_raw as *const c_void,
        );

        if hwnd.is_null() {
            drop(Box::from_raw(state_raw));
            return;
        }

        ShowWindow(hwnd, SW_SHOW);
        UpdateWindow(hwnd);

        let mut msg = std::mem::zeroed();
        while GetMessageW(&mut msg, ptr::null_mut(), 0, 0) > 0 {
            TranslateMessage(&msg);
            DispatchMessageW(&msg);
        }
    }
}
