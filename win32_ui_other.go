//go:build !windows

package main

import (
	"fmt"
	"os"
)

func runNativeApp() {
	fmt.Fprintln(os.Stderr, "Kite Agent está diseñado para ejecutarse de forma nativa en Windows (Win32 API).")
	fmt.Fprintln(os.Stderr, "En Linux/macOS puedes ejecutar las pruebas unitarias con: go test ./...")
	fmt.Fprintln(os.Stderr, "Para generar el ejecutable de Windows: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags=\"-s -w -H=windowsgui\" -o kite-agent.exe .")
}
