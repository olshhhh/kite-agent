package main

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type ProviderID string

const (
	ProviderGoogle     ProviderID = "google"
	ProviderOpenAI     ProviderID = "openai"
	ProviderAnthropic  ProviderID = "anthropic"
	ProviderOpenRouter ProviderID = "openrouter"
	ProviderGroq       ProviderID = "groq"
	ProviderDeepSeek   ProviderID = "deepseek"
	ProviderOllama     ProviderID = "ollama"
	ProviderCustom     ProviderID = "custom"
)

type ProviderMeta struct {
	ID             ProviderID
	Name           string
	Protocol       string // "gemini", "anthropic", "openai"
	DefaultURL     string
	DefaultModel   string
	KeyPlaceholder string
	Models         []string
	RequiresKey    bool
	Description    string
}

type ProviderConfig struct {
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
	BaseURL string `json:"baseUrl"`
}

type ChatMessage struct {
	ID        string `json:"id"`
	Role      string `json:"role"` // "user" | "assistant"
	Content   string `json:"content"`
	CreatedAt string `json:"createdAt"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
}

type ChatSession struct {
	ID        string        `json:"id"`
	Title     string        `json:"title"`
	CreatedAt string        `json:"createdAt"`
	UpdatedAt string        `json:"updatedAt"`
	Provider  ProviderID    `json:"provider"`
	Model     string        `json:"model"`
	Messages  []ChatMessage `json:"messages"`
}

type AgentSettings struct {
	ActiveProvider     ProviderID                    `json:"activeProvider"`
	Providers          map[ProviderID]ProviderConfig `json:"providers"`
	SystemPrompt       string                        `json:"systemPrompt"`
	Temperature        float64                       `json:"temperature"`
	MaxContextMessages int                           `json:"maxContextMessages"`
	LightweightMode    bool                          `json:"lightweightMode"`
	Theme              string                        `json:"theme"` // "light" | "dark"
}

type AgentPreset struct {
	Name   string
	Prompt string
}

const MaxLightweightRenderedMessages = 40

var idCounter uint64

var catalog = []ProviderMeta{
	{
		ID:             ProviderGoogle,
		Name:           "Google AI Studio (Gemini)",
		Protocol:       "gemini",
		DefaultURL:     "https://generativelanguage.googleapis.com/v1beta",
		DefaultModel:   "gemini-2.5-flash",
		KeyPlaceholder: "AIza...",
		Models:         []string{"gemini-2.5-flash", "gemini-2.5-pro", "gemini-2.0-flash"},
		RequiresKey:    true,
		Description:    "API directa de Google AI Studio (Gemini 2.5 / 2.0).",
	},
	{
		ID:             ProviderOpenAI,
		Name:           "OpenAI",
		Protocol:       "openai",
		DefaultURL:     "https://api.openai.com/v1",
		DefaultModel:   "gpt-4o-mini",
		KeyPlaceholder: "sk-...",
		Models:         []string{"gpt-4o-mini", "gpt-4o", "gpt-4.1-mini", "o3-mini"},
		RequiresKey:    true,
		Description:    "API oficial de OpenAI (GPT-4o, GPT-4.1, o3-mini).",
	},
	{
		ID:             ProviderAnthropic,
		Name:           "Anthropic Claude",
		Protocol:       "anthropic",
		DefaultURL:     "https://api.anthropic.com/v1",
		DefaultModel:   "claude-sonnet-4-20250514",
		KeyPlaceholder: "sk-ant-...",
		Models:         []string{"claude-sonnet-4-20250514", "claude-3-7-sonnet-latest", "claude-3-5-haiku-latest"},
		RequiresKey:    true,
		Description:    "API Messages oficial de Anthropic Claude.",
	},
	{
		ID:             ProviderOpenRouter,
		Name:           "OpenRouter",
		Protocol:       "openai",
		DefaultURL:     "https://openrouter.ai/api/v1",
		DefaultModel:   "openai/gpt-4o-mini",
		KeyPlaceholder: "sk-or-...",
		Models:         []string{"openai/gpt-4o-mini", "anthropic/claude-3.5-sonnet", "google/gemini-2.5-flash", "meta-llama/llama-3.3-70b-instruct"},
		RequiresKey:    true,
		Description:    "Puerta unificada compatible con OpenAI para múltiples modelos.",
	},
	{
		ID:             ProviderGroq,
		Name:           "Groq",
		Protocol:       "openai",
		DefaultURL:     "https://api.groq.com/openai/v1",
		DefaultModel:   "llama-3.3-70b-versatile",
		KeyPlaceholder: "gsk_...",
		Models:         []string{"llama-3.3-70b-versatile", "llama-3.1-8b-instant", "mixtral-8x7b-32768"},
		RequiresKey:    true,
		Description:    "Inferencia de muy baja latencia compatible con OpenAI.",
	},
	{
		ID:             ProviderDeepSeek,
		Name:           "DeepSeek",
		Protocol:       "openai",
		DefaultURL:     "https://api.deepseek.com/v1",
		DefaultModel:   "deepseek-chat",
		KeyPlaceholder: "sk-...",
		Models:         []string{"deepseek-chat", "deepseek-reasoner"},
		RequiresKey:    true,
		Description:    "Modelos DeepSeek Chat y DeepSeek Reasoner.",
	},
	{
		ID:             ProviderOllama,
		Name:           "Ollama (Local)",
		Protocol:       "openai",
		DefaultURL:     "http://127.0.0.1:11434/v1",
		DefaultModel:   "llama3.2",
		KeyPlaceholder: "(opcional en local)",
		Models:         []string{"llama3.2", "qwen2.5:7b", "mistral", "phi3"},
		RequiresKey:    false,
		Description:    "Modelos ejecutándose localmente vía Ollama sin enviar datos fuera.",
	},
	{
		ID:             ProviderCustom,
		Name:           "Endpoint Personalizado (OpenAI)",
		Protocol:       "openai",
		DefaultURL:     "http://127.0.0.1:8080/v1",
		DefaultModel:   "local-model",
		KeyPlaceholder: "API key (si el servidor la requiere)",
		Models:         []string{"local-model"},
		RequiresKey:    false,
		Description:    "Cualquier servidor compatible con /chat/completions (LM Studio, vLLM, etc.).",
	},
}

var AgentPresets = []AgentPreset{
	{
		Name:   "Asistente General Claro",
		Prompt: "Eres Kite Agent, un asistente útil, directo y preciso. Responde en el idioma del usuario con explicaciones claras y pasos prácticos.",
	},
	{
		Name:   "Programador / Windows & Sistemas",
		Prompt: "Eres un ingeniero de software senior especialista en Windows, automatización, Go, C, PowerShell y depuración. Da soluciones concretas, código limpio y comandos exactos sin relleno.",
	},
	{
		Name:   "Redactor y Síntesis Rápida",
		Prompt: "Eres un editor conciso. Resume información, mejora la redacción y estructura tus respuestas con puntos breves y fáciles de leer.",
	},
	{
		Name:   "Tutor Paso a Paso",
		Prompt: "Explica conceptos técnicos de forma sencilla y progresiva, usando ejemplos breves y verificando que cada paso sea fácil de seguir.",
	},
}

func AllProviders() []ProviderMeta {
	return catalog
}

func GetProviderMeta(id ProviderID) ProviderMeta {
	for _, p := range catalog {
		if p.ID == id {
			return p
		}
	}
	return catalog[0]
}

func IsValidProviderID(raw string) (ProviderID, bool) {
	id := ProviderID(strings.TrimSpace(strings.ToLower(raw)))
	for _, p := range catalog {
		if p.ID == id {
			return id, true
		}
	}
	return "", false
}

func NextID(prefix string) string {
	n := atomic.AddUint64(&idCounter, 1)
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixMilli(), n)
}

func NowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func FormatDisplayTime(iso string) string {
	if iso == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return ""
	}
	return t.Local().Format("15:04")
}

func DefaultSettings() AgentSettings {
	providers := make(map[ProviderID]ProviderConfig, len(catalog))
	for _, p := range catalog {
		providers[p.ID] = ProviderConfig{
			APIKey:  "",
			Model:   p.DefaultModel,
			BaseURL: p.DefaultURL,
		}
	}
	return AgentSettings{
		ActiveProvider:     ProviderGoogle,
		Providers:          providers,
		SystemPrompt:       AgentPresets[0].Prompt,
		Temperature:        0.7,
		MaxContextMessages: 16,
		LightweightMode:    true,
		Theme:              "light",
	}
}

func NormalizeSettings(s *AgentSettings) {
	if s == nil {
		return
	}
	if _, ok := IsValidProviderID(string(s.ActiveProvider)); !ok {
		s.ActiveProvider = ProviderGoogle
	}
	if s.Providers == nil {
		s.Providers = make(map[ProviderID]ProviderConfig, len(catalog))
	}
	for _, p := range catalog {
		cfg, ok := s.Providers[p.ID]
		if !ok {
			s.Providers[p.ID] = ProviderConfig{
				Model:   p.DefaultModel,
				BaseURL: p.DefaultURL,
			}
			continue
		}
		if strings.TrimSpace(cfg.Model) == "" {
			cfg.Model = p.DefaultModel
		}
		if strings.TrimSpace(cfg.BaseURL) == "" {
			cfg.BaseURL = p.DefaultURL
		}
		s.Providers[p.ID] = cfg
	}
	if s.Temperature < 0 {
		s.Temperature = 0
	} else if s.Temperature > 2.0 {
		s.Temperature = 2.0
	}
	if s.MaxContextMessages <= 0 {
		s.MaxContextMessages = 16
	} else if s.MaxContextMessages > 100 {
		s.MaxContextMessages = 100
	}
	if s.Theme != "dark" && s.Theme != "light" {
		s.Theme = "light"
	}
}

func CreateNewChat(provider ProviderID, model string) ChatSession {
	now := NowISO()
	meta := GetProviderMeta(provider)
	if strings.TrimSpace(model) == "" {
		model = meta.DefaultModel
	}
	return ChatSession{
		ID:        NextID("chat"),
		Title:     "Nueva conversación",
		CreatedAt: now,
		UpdatedAt: now,
		Provider:  meta.ID,
		Model:     model,
		Messages:  []ChatMessage{},
	}
}

func DeriveChatTitle(text string) string {
	clean := strings.Join(strings.Fields(text), " ")
	if clean == "" {
		return "Nueva conversación"
	}
	const maxRunes = 44
	if utf8.RuneCountInString(clean) <= maxRunes {
		return clean
	}
	runes := []rune(clean)
	return string(runes[:maxRunes]) + "..."
}

func SliceContextWindow(messages []ChatMessage, maxMessages int) []ChatMessage {
	if maxMessages <= 0 || len(messages) <= maxMessages {
		out := make([]ChatMessage, len(messages))
		copy(out, messages)
		return out
	}
	start := len(messages) - maxMessages
	out := make([]ChatMessage, maxMessages)
	copy(out, messages[start:])
	return out
}

func FilterChatIndices(chats []ChatSession, query string) []int {
	q := strings.ToLower(strings.TrimSpace(query))
	indices := make([]int, 0, len(chats))
	if q == "" {
		for i := range chats {
			indices = append(indices, i)
		}
		return indices
	}
	for i, chat := range chats {
		if strings.Contains(strings.ToLower(chat.Title), q) {
			indices = append(indices, i)
			continue
		}
		for _, m := range chat.Messages {
			if strings.Contains(strings.ToLower(m.Content), q) {
				indices = append(indices, i)
				break
			}
		}
	}
	return indices
}

func NormalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func FormatConversationText(chat *ChatSession, lightweight bool) string {
	if chat == nil || len(chat.Messages) == 0 {
		return "Kite Agent listo (100% Nativo Win32, sin WebView).\r\n\r\n" +
			"1) Ve a \"Proveedores / API Keys\" para ingresar tu API key (Google AI Studio, OpenAI, Claude, Groq, DeepSeek u Ollama).\r\n" +
			"2) Escribe tu mensaje abajo y presiona Enter para enviar (Shift+Enter para salto de línea).\r\n" +
			"3) Tus chats se guardan automáticamente en la carpeta portable ./kite-data/ junto al ejecutable."
	}

	msgs := chat.Messages
	omitted := 0
	if lightweight && len(msgs) > MaxLightweightRenderedMessages {
		omitted = len(msgs) - MaxLightweightRenderedMessages
		msgs = msgs[omitted:]
	}

	var b strings.Builder
	b.Grow(len(msgs)*192 + 128)
	if omitted > 0 {
		fmt.Fprintf(&b, "[Modo Ultra Ligero activo: mostrando los últimos %d de %d mensajes para ahorrar memoria y CPU]\r\n\r\n", len(msgs), len(chat.Messages))
	}

	for i, m := range msgs {
		if i > 0 {
			b.WriteString("\r\n------------------------------------------------------------\r\n\r\n")
		}
		tm := FormatDisplayTime(m.CreatedAt)
		if m.Role == "user" {
			b.WriteString("TÚ")
			if tm != "" {
				b.WriteString(" [")
				b.WriteString(tm)
				b.WriteString("]")
			}
		} else {
			b.WriteString("KITE AGENT")
			if m.Model != "" {
				b.WriteString(" (")
				b.WriteString(m.Model)
				b.WriteString(")")
			}
			if tm != "" {
				b.WriteString(" [")
				b.WriteString(tm)
				b.WriteString("]")
			}
		}
		b.WriteString(":\r\n")
		b.WriteString(NormalizeNewlines(m.Content))
		b.WriteString("\r\n")
	}

	return b.String()
}
