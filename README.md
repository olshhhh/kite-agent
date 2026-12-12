# Kite Agent — Agente de IA 100% Nativo para Windows

Aplicación de escritorio **100% nativa en Rust y Win32 API**, **sin WebView2, sin Chromium, sin Electron y sin Node.js**, diseñada para arrancar al instante y consumir menos de 10 MB de RAM tanto en PCs modernos (Windows 10/11) como en equipos antiguos (Windows 7/8/8.1, discos mecánicos o poca memoria).

## Optimizaciones clave

- **Cero dependencias externas en Windows**: compilado con enlazado estático de CRT (`+crt-static`), sin WebView2, sin Chromium, sin Visual C++ Redistributable (`vcruntime140.dll`), sin .NET ni instaladores. Solo ejecutas `kite-agent.exe`.
- **Cero WebView / Cero Chromium**: interfaz integrada directamente en la app sobre controles nativos de Windows (`user32.dll`, `gdi32.dll`, `comctl32.dll`, `comdlg32.dll`), sin procesos ocultos ni aceleración GPU obligatoria.
- **Sin runtime Tokio**: las peticiones HTTPS usan `ureq` + `rustls` en un hilo bajo demanda (`0` hilos en espera cuando está en reposo) con pool HTTP reutilizable y certificados raíz integrados (funciona incluso en Windows 7 sin actualizar certificados).
- **Zero-Install Portable**: al ejecutar `kite-agent.exe` en cualquier carpeta o USB, crea `./kite-data/` junto al ejecutable y guarda `chats.json` y `settings.json` en formato compacto mediante escritura atómica (`.tmp` + `rename`).
- **Modo Ultra Ligero y DPI dinámico**: recorte de mensajes renderizados a los últimos 40 para CPU/GDI antiguos, atajos `Ctrl+A` / `Enter`, copiado directo al portapapeles de Windows y detección dinámica de DPI (`SetProcessDpiAwarenessContext` con fallback seguro a `SetProcessDPIAware` en Windows 7).

## Servicios compatibles (BYOK — Tu propia API Key)

- **Google AI Studio (Gemini)** (`gemini-2.5-flash`, `gemini-2.5-pro`, `gemini-2.0-flash`)
- **OpenAI** (`gpt-4o-mini`, `gpt-4o`, `gpt-4.1-mini`, `o3-mini`)
- **Anthropic Claude** (`claude-sonnet-4-20250514`, `claude-3-7-sonnet-latest`, `claude-3-5-haiku-latest`)
- **OpenRouter**, **Groq**, **DeepSeek**
- **Ollama** y **Endpoints personalizados compatibles con OpenAI**

## Requisitos y compilación en Windows

1. Instalar **Rust** (`rustup`) con toolchain MSVC para Windows (`x86_64-pc-windows-msvc` o `i686-pc-windows-msvc` para PCs de 32 bits).
2. Clonar el repositorio y compilar el ejecutable portable optimizado por tamaño y velocidad:

```bash
git clone https://github.com/olshhhh/kite-agent.git
cd kite-agent
cargo build --release
```

El binario único queda en:
`target/release/kite-agent.exe` (~2.5 MB, listo para copiar y usar sin instalador).

## Pruebas unitarias

```bash
cargo test
```
