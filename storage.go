package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type StoragePaths struct {
	DataDir      string
	ChatsFile    string
	SettingsFile string
	IsPortable   bool
}

type WorkspaceData struct {
	Chats         []ChatSession
	Settings      AgentSettings
	Paths         StoragePaths
	ChatsBytes    int64
	SettingsBytes int64
}

type BackupBundle struct {
	App        string         `json:"app"`
	Version    int            `json:"version"`
	ExportedAt string         `json:"exportedAt"`
	Chats      []ChatSession  `json:"chats"`
	Settings   *AgentSettings `json:"settings,omitempty"`
}

func isDirWritable(dir string) bool {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(dir, ".kite-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func ResolveDataDir() StoragePaths {
	var portableDir string
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidate := filepath.Join(exeDir, "kite-data")
		if isDirWritable(candidate) {
			portableDir = candidate
			return StoragePaths{
				DataDir:      portableDir,
				ChatsFile:    filepath.Join(portableDir, "chats.json"),
				SettingsFile: filepath.Join(portableDir, "settings.json"),
				IsPortable:   true,
			}
		}
	}

	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
			base = cfgDir
		} else {
			base = "."
		}
	}
	fallbackDir := filepath.Join(base, "KiteAgent")
	_ = os.MkdirAll(fallbackDir, 0o755)
	return StoragePaths{
		DataDir:      fallbackDir,
		ChatsFile:    filepath.Join(fallbackDir, "chats.json"),
		SettingsFile: filepath.Join(fallbackDir, "settings.json"),
		IsPortable:   false,
	}
}

func atomicWriteJSON(targetPath string, value any) (int64, error) {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, fmt.Errorf("no se pudo crear la carpeta %s: %w", dir, err)
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return 0, fmt.Errorf("error serializando JSON: %w", err)
	}

	tmp, err := os.CreateTemp(dir, "*.json.tmp")
	if err != nil {
		return 0, fmt.Errorf("no se pudo crear archivo temporal en %s: %w", dir, err)
	}
	tmpPath := tmp.Name()

	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return 0, fmt.Errorf("error escribiendo archivo temporal: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return 0, fmt.Errorf("error sincronizando disco: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, fmt.Errorf("error cerrando archivo temporal: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return 0, fmt.Errorf("error guardando %s: %w", targetPath, err)
	}
	cleanup = false
	return int64(len(raw)), nil
}

func fileByteSize(path string) int64 {
	if info, err := os.Stat(path); err == nil {
		return info.Size()
	}
	return 0
}

func LoadWorkspaceFromPaths(paths StoragePaths) (WorkspaceData, error) {
	ws := WorkspaceData{
		Settings: DefaultSettings(),
		Paths:    paths,
	}

	if raw, err := os.ReadFile(paths.SettingsFile); err == nil && len(raw) > 0 {
		var loaded AgentSettings
		if uErr := json.Unmarshal(raw, &loaded); uErr == nil {
			NormalizeSettings(&loaded)
			ws.Settings = loaded
		}
		ws.SettingsBytes = int64(len(raw))
	} else {
		if sz, sErr := SaveSettings(paths, ws.Settings); sErr == nil {
			ws.SettingsBytes = sz
		}
	}

	if raw, err := os.ReadFile(paths.ChatsFile); err == nil && len(raw) > 0 {
		var chats []ChatSession
		if uErr := json.Unmarshal(raw, &chats); uErr == nil {
			for i := range chats {
				if chats[i].Messages == nil {
					chats[i].Messages = []ChatMessage{}
				}
				if _, ok := IsValidProviderID(string(chats[i].Provider)); !ok {
					chats[i].Provider = ws.Settings.ActiveProvider
				}
			}
			ws.Chats = chats
		}
		ws.ChatsBytes = int64(len(raw))
	}

	if len(ws.Chats) == 0 {
		activeCfg := ws.Settings.Providers[ws.Settings.ActiveProvider]
		ws.Chats = []ChatSession{CreateNewChat(ws.Settings.ActiveProvider, activeCfg.Model)}
		if sz, sErr := SaveChats(paths, ws.Chats); sErr == nil {
			ws.ChatsBytes = sz
		}
	}

	return ws, nil
}

func LoadWorkspace() (WorkspaceData, error) {
	return LoadWorkspaceFromPaths(ResolveDataDir())
}

func SaveChats(paths StoragePaths, chats []ChatSession) (int64, error) {
	if chats == nil {
		chats = []ChatSession{}
	}
	return atomicWriteJSON(paths.ChatsFile, chats)
}

func SaveSettings(paths StoragePaths, settings AgentSettings) (int64, error) {
	NormalizeSettings(&settings)
	return atomicWriteJSON(paths.SettingsFile, settings)
}

func cloneSettingsForBackup(s AgentSettings, includeKeys bool) AgentSettings {
	NormalizeSettings(&s)
	out := s
	out.Providers = make(map[ProviderID]ProviderConfig, len(s.Providers))
	for id, cfg := range s.Providers {
		if !includeKeys {
			cfg.APIKey = ""
		}
		out.Providers[id] = cfg
	}
	return out
}

func ExportBackup(filePath string, chats []ChatSession, settings AgentSettings, includeKeys bool) error {
	cleanSettings := cloneSettingsForBackup(settings, includeKeys)
	bundle := BackupBundle{
		App:        "kite-agent",
		Version:    1,
		ExportedAt: NowISO(),
		Chats:      chats,
		Settings:   &cleanSettings,
	}
	_, err := atomicWriteJSON(filePath, bundle)
	return err
}

func ImportBackup(filePath string) ([]ChatSession, *AgentSettings, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("no se pudo leer el respaldo: %w", err)
	}
	var bundle BackupBundle
	if err := json.Unmarshal(raw, &bundle); err == nil && (len(bundle.Chats) > 0 || bundle.Settings != nil || bundle.App != "") {
		for i := range bundle.Chats {
			if bundle.Chats[i].Messages == nil {
				bundle.Chats[i].Messages = []ChatMessage{}
			}
		}
		if bundle.Settings != nil {
			NormalizeSettings(bundle.Settings)
		}
		return bundle.Chats, bundle.Settings, nil
	}

	var rawChats []ChatSession
	if err := json.Unmarshal(raw, &rawChats); err == nil && len(rawChats) > 0 {
		for i := range rawChats {
			if rawChats[i].Messages == nil {
				rawChats[i].Messages = []ChatMessage{}
			}
		}
		return rawChats, nil, nil
	}

	return nil, nil, errors.New("el archivo JSON no tiene un formato de respaldo válido de Kite Agent")
}

func FormatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	}
	return fmt.Sprintf("%.2f MB", float64(n)/(1024.0*1024.0))
}
