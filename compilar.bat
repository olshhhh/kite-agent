@echo off
setlocal
cd /d "%~dp0"

where go >nul 2>nul
if errorlevel 1 (
    echo [ERROR] No se encontro Go instalado en el sistema.
    echo Instala Go en 15 segundos desde https://go.dev/dl/ ^(sin Visual Studio ni C++^)
    echo o ejecuta en PowerShell: winget install GoLang.Go
    pause
    exit /b 1
)

set CGO_ENABLED=0
set GOOS=windows

if "%~1"=="32" (
    set GOARCH=386
    set OUT=kite-agent-32bit.exe
    echo Compilando Kite Agent para Windows 32-bit ^(PCs antiguos^)...
) else (
    set GOARCH=amd64
    set OUT=kite-agent.exe
    echo Compilando Kite Agent para Windows 64-bit...
)

go build -trimpath -ldflags="-s -w -H=windowsgui" -o "%OUT%" .
if errorlevel 1 (
    echo [ERROR] Fallo la compilacion.
    pause
    exit /b 1
)

echo.
echo [OK] Compilado correctamente: %CD%\%OUT%
echo Puedes copiar %OUT% a cualquier carpeta o USB y abrirlo directamente (Zero-Install).
pause
