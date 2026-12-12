#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod app_state;
mod providers;
mod storage;
#[cfg(windows)]
mod win32_ui;

fn main() {
    #[cfg(windows)]
    {
        win32_ui::run_native_app();
    }

    #[cfg(not(windows))]
    {
        eprintln!(
            "Kite Agent utiliza la API nativa Win32 de Windows (sin WebView ni Chromium).\n\
             Compílalo y ejecútalo en Windows con: cargo build --release"
        );
    }
}
