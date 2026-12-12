package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeriveChatTitleAndWindowing(t *testing.T) {
	short := DeriveChatTitle("   Hola   mundo   desde   Windows   ")
	if short != "Hola mundo desde Windows" {
		t.Fatalf("título inesperado: %q", short)
	}

	long := DeriveChatTitle("Este es un mensaje bastante largo con acentos áéíóú para probar el recorte seguro por runas UTF-8")
	if !strings.HasSuffix(long, "...") {
		t.Fatalf("se esperaba sufijo '...' en título largo: %q", long)
	}

	msgs := make([]ChatMessage, 10)
	for i := range msgs {
		msgs[i] = ChatMessage{ID: NextID("m"), Role: "user", Content: "msg"}
	}
	sliced := SliceContextWindow(msgs, 4)
	if len(sliced) != 4 || sliced[0].ID != msgs[6].ID {
		t.Fatalf("SliceContextWindow no tomó los últimos 4 mensajes correctamente")
	}
}

func TestFilterChatsAndLightweightTranscript(t *testing.T) {
	chats := []ChatSession{
		{
			ID:    "1",
			Title: "Ayuda con Go",
			Messages: []ChatMessage{
				{Role: "user", Content: "Como compilo sin C++"},
			},
		},
		{
			ID:    "2",
			Title: "Receta de cocina",
			Messages: []ChatMessage{
				{Role: "user", Content: "Ingredientes"},
			},
		},
	}

	idxs := FilterChatIndices(chats, "compilo")
	if len(idxs) != 1 || idxs[0] != 0 {
		t.Fatalf("FilterChatIndices falló, obtuvo %v", idxs)
	}

	bigChat := ChatSession{ID: "big", Title: "Largo"}
	for i := 0; i < 55; i++ {
		bigChat.Messages = append(bigChat.Messages, ChatMessage{
			Role:    "user",
			Content: "línea de prueba",
		})
	}
	txt := FormatConversationText(&bigChat, true)
	if !strings.Contains(txt, "mostrando los últimos 40 de 55 mensajes") {
		t.Fatalf("Modo Ultra Ligero no truncó la vista como se esperaba")
	}
	if !strings.Contains(txt, "\r\n") {
		t.Fatalf("el texto formateado debe usar CRLF para controles EDIT de Win32")
	}
}

func TestBuildAndParseProviders(t *testing.T) {
	history := []ChatMessage{
		{Role: "user", Content: "Hola"},
		{Role: "assistant", Content: "Buenas"},
		{Role: "user", Content: "Dime OK"},
	}

	// Google Gemini
	specG, err := BuildRequest(ProviderGoogle, ProviderConfig{
		APIKey: "AIza-test",
		Model:  "gemini-2.5-flash",
	}, "Sé breve", 0.5, history)
	if err != nil {
		t.Fatalf("BuildRequest Google falló: %v", err)
	}
	if !strings.Contains(specG.URL, "models/gemini-2.5-flash:generateContent") {
		t.Fatalf("endpoint Gemini inesperado: %s", specG.URL)
	}
	if specG.Headers["x-goog-api-key"] != "AIza-test" {
		t.Fatalf("falta header x-goog-api-key")
	}
	replyG, err := ParseResponse("gemini", []byte(`{"candidates":[{"content":{"parts":[{"text":"OK desde Gemini"}]}}]}`))
	if err != nil || replyG != "OK desde Gemini" {
		t.Fatalf("ParseResponse Gemini falló: %v / %q", err, replyG)
	}

	// Anthropic Claude
	specA, err := BuildRequest(ProviderAnthropic, ProviderConfig{
		APIKey: "sk-ant-test",
		Model:  "claude-sonnet-4-20250514",
	}, "Sé breve", 0.5, history)
	if err != nil {
		t.Fatalf("BuildRequest Anthropic falló: %v", err)
	}
	if specA.Headers["x-api-key"] != "sk-ant-test" || specA.Headers["anthropic-version"] == "" {
		t.Fatalf("headers Anthropic inválidos: %v", specA.Headers)
	}
	replyA, err := ParseResponse("anthropic", []byte(`{"content":[{"type":"text","text":"OK desde Claude"}]}`))
	if err != nil || replyA != "OK desde Claude" {
		t.Fatalf("ParseResponse Anthropic falló: %v / %q", err, replyA)
	}

	// OpenAI-compatible (and mock HTTP roundtrip)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Fatalf("path inesperado: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Fatalf("Authorization inesperado: %s", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "OK desde servidor mock"}},
			},
		})
	}))
	defer srv.Close()

	replyO, err := SendRequest(ProviderOpenAI, ProviderConfig{
		APIKey:  "sk-test",
		Model:   "gpt-4o-mini",
		BaseURL: srv.URL,
	}, "Sé breve", 0.2, history)
	if err != nil || replyO != "OK desde servidor mock" {
		t.Fatalf("SendRequest OpenAI mock falló: %v / %q", err, replyO)
	}

	errText := FormatHTTPError(401, []byte(`{"error":{"message":"Incorrect API key"}}`))
	if !strings.Contains(errText, "HTTP 401") || !strings.Contains(errText, "Incorrect API key") {
		t.Fatalf("FormatHTTPError inesperado: %q", errText)
	}
}

func TestStoragePersistenceAndBackup(t *testing.T) {
	dir := t.TempDir()
	paths := StoragePaths{
		DataDir:      dir,
		ChatsFile:    filepath.Join(dir, "chats.json"),
		SettingsFile: filepath.Join(dir, "settings.json"),
		IsPortable:   true,
	}

	ws, err := LoadWorkspaceFromPaths(paths)
	if err != nil {
		t.Fatalf("LoadWorkspaceFromPaths falló: %v", err)
	}
	if len(ws.Chats) != 1 {
		t.Fatalf("se esperaba 1 chat inicial, hay %d", len(ws.Chats))
	}

	ws.Settings.Providers[ProviderOpenAI] = ProviderConfig{
		APIKey:  "sk-secreta-local",
		Model:   "gpt-4o-mini",
		BaseURL: "https://api.openai.com/v1",
	}
	ws.Chats[0].Title = "Prueba persistente"
	ws.Chats[0].Messages = append(ws.Chats[0].Messages, ChatMessage{
		ID:        "m1",
		Role:      "user",
		Content:   "Hola disco",
		CreatedAt: NowISO(),
	})

	if _, err := SaveSettings(paths, ws.Settings); err != nil {
		t.Fatalf("SaveSettings falló: %v", err)
	}
	if _, err := SaveChats(paths, ws.Chats); err != nil {
		t.Fatalf("SaveChats falló: %v", err)
	}

	reloaded, err := LoadWorkspaceFromPaths(paths)
	if err != nil {
		t.Fatalf("recarga falló: %v", err)
	}
	if reloaded.Chats[0].Title != "Prueba persistente" || len(reloaded.Chats[0].Messages) != 1 {
		t.Fatalf("datos de chat no persistieron correctamente")
	}
	if reloaded.Settings.Providers[ProviderOpenAI].APIKey != "sk-secreta-local" {
		t.Fatalf("API key no persistió correctamente")
	}

	backupPath := filepath.Join(dir, "backup.json")
	if err := ExportBackup(backupPath, reloaded.Chats, reloaded.Settings, false); err != nil {
		t.Fatalf("ExportBackup falló: %v", err)
	}

	impChats, impSettings, err := ImportBackup(backupPath)
	if err != nil {
		t.Fatalf("ImportBackup falló: %v", err)
	}
	if len(impChats) != 1 || impChats[0].Title != "Prueba persistente" {
		t.Fatalf("chats importados no coinciden")
	}
	if impSettings == nil || impSettings.Providers[ProviderOpenAI].APIKey != "" {
		t.Fatalf("el respaldo sin incluir keys debía limpiar las API keys")
	}
}
