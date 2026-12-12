# Kite Agent — Agente de IA 100% Nativo para Windows

Aplicación de escritorio **100% nativa en Go puro (`CGO_ENABLED=0`) y Win32 API**, **sin WebView2, sin Chromium, sin Electron, sin Rust y sin Visual Studio C++ Build Tools**. Diseñada para arrancar al instante y consumir muy poca memoria (~8–12 MB de RAM) tanto en PCs modernos (Windows 10/11) como en equipos antiguos (Windows 7 SP1, 8/8.1, procesadores de 32 bits o poca RAM).

## Por qué este stack cumple todo sin complicaciones

- **Cero Rust / Cero Visual Studio C++**: solo usa la librería estándar de **Go** (`net/http`, `encoding/json`, `syscall`). El instalador oficial de Go pesa ~70 MB, se instala en segundos y compila el `.exe` final en ~1–2 segundos sin compiladores de C/C++.
- **Cero WebView / Cero Chromium**: toda la interfaz está integrada directamente en el ejecutable usando controles nativos de Windows (`user32.dll`, `gdi32.dll`, `comctl32.dll`, `comdlg32.dll`), sin procesos ocultos ni requisitos de GPU.
- **Zero-Install Portable**: el resultado es un único archivo `kite-agent.exe` (~4–5 MB, cero DLLs externas). Al abrirlo en cualquier carpeta o memoria USB, crea automáticamente `./kite-data/` junto al ejecutable para guardar `chats.json` y `settings.json` en formato JSON compacto mediante escritura atómica (`.tmp` + `rename`).
- **Compatible con PCs viejos y nuevos**:
  - **Modo Ultra Ligero**: limita el renderizado de la transcripción a los últimos 40 mensajes para evitar carga en CPUs antiguos.
  - **TLS moderno integrado**: `crypto/tls` viene dentro de `kite-agent.exe`, funcionando sin depender de librerías externas ni certificados antiguos del sistema.
  - **DPI dinámico**: detección automática para pantallas HD/4K (`SetProcessDpiAwarenessContext`) con respaldo seguro (`SetProcessDPIAware`) en Windows 7/8.
  - **Atajos nativos**: `Enter` para enviar, `Shift+Enter` para salto de línea, `Ctrl+A` para seleccionar todo y botón **Copiar Resp.** al portapapeles de Windows.

## Proveedores compatibles (BYOK — Tu propia API Key)

- **Google AI Studio (Gemini)** (`gemini-2.5-flash`, `gemini-2.5-pro`, `gemini-2.0-flash`)
- **OpenAI** (`gpt-4o-mini`, `gpt-4o`, `gpt-4.1-mini`, `o3-mini`)
- **Anthropic Claude** (`claude-sonnet-4-20250514`, `claude-3-7-sonnet-latest`, `claude-3-5-haiku-latest`)
- **OpenRouter**, **Groq**, **DeepSeek**
- **Ollama (Local)** y **Endpoints personalizados compatibles con OpenAI**

## Cómo compilar y ejecutar en Windows

1. Instala **Go** (sin Visual Studio ni dependencias extra):
   - Opción rápida en CMD/PowerShell: `winget install GoLang.Go`
   - O descarga el instalador oficial: https://go.dev/dl/
2. Clona el repositorio:

```bash
git clone https://github.com/olshhhh/kite-agent.git
cd kite-agent
```

3. Haz doble clic en **`compilar.bat`** (o ejecuta manualmente en CMD):

```bat
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H=windowsgui" -o kite-agent.exe .
```

Para generar una versión **32-bit** compatible con PCs muy antiguos:

```bat
compilar.bat 32
```

4. Abre **`kite-agent.exe`** (o cópialo a cualquier carpeta o USB; no requiere instalación).

## Pruebas unitarias

```bash
go test -v ./...
```
