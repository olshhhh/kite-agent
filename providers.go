package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxResponseBytes = 8 * 1024 * 1024 // 8 MB safety limit

var sharedHTTPClient = &http.Client{
	Timeout: 120 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     60 * time.Second,
	},
}

type RequestSpec struct {
	URL      string
	Headers  map[string]string
	Body     []byte
	Protocol string
}

func BuildRequest(
	provider ProviderID,
	cfg ProviderConfig,
	systemPrompt string,
	temperature float64,
	history []ChatMessage,
) (RequestSpec, error) {
	meta := GetProviderMeta(provider)
	apiKey := strings.TrimSpace(cfg.APIKey)
	if meta.RequiresKey && apiKey == "" {
		return RequestSpec{}, fmt.Errorf("falta la API key para %s; configúrala en 'Proveedores / API Keys'", meta.Name)
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = strings.TrimRight(meta.DefaultURL, "/")
	}
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		return RequestSpec{}, fmt.Errorf("la URL base debe comenzar con http:// o https://")
	}

	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		model = meta.DefaultModel
	}

	sysPrompt := strings.TrimSpace(systemPrompt)

	switch meta.Protocol {
	case "gemini":
		endpoint := fmt.Sprintf("%s/models/%s:generateContent", baseURL, url.PathEscape(model))
		contents := make([]map[string]any, 0, len(history))
		for _, m := range history {
			role := "user"
			if m.Role == "assistant" {
				role = "model"
			}
			contents = append(contents, map[string]any{
				"role": role,
				"parts": []map[string]string{
					{"text": m.Content},
				},
			})
		}
		payload := map[string]any{
			"contents": contents,
			"generationConfig": map[string]any{
				"temperature": temperature,
			},
		}
		if sysPrompt != "" {
			payload["systemInstruction"] = map[string]any{
				"parts": []map[string]string{
					{"text": sysPrompt},
				},
			}
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return RequestSpec{}, err
		}
		headers := map[string]string{
			"Content-Type":   "application/json",
			"x-goog-api-key": apiKey,
		}
		return RequestSpec{
			URL:      endpoint,
			Headers:  headers,
			Body:     raw,
			Protocol: "gemini",
		}, nil

	case "anthropic":
		endpoint := fmt.Sprintf("%s/messages", baseURL)
		msgs := make([]map[string]string, 0, len(history))
		for _, m := range history {
			role := "user"
			if m.Role == "assistant" {
				role = "assistant"
			}
			msgs = append(msgs, map[string]string{
				"role":    role,
				"content": m.Content,
			})
		}
		payload := map[string]any{
			"model":       model,
			"max_tokens":  4096,
			"temperature": temperature,
			"messages":    msgs,
		}
		if sysPrompt != "" {
			payload["system"] = sysPrompt
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return RequestSpec{}, err
		}
		headers := map[string]string{
			"Content-Type":      "application/json",
			"x-api-key":         apiKey,
			"anthropic-version": "2023-06-01",
		}
		return RequestSpec{
			URL:      endpoint,
			Headers:  headers,
			Body:     raw,
			Protocol: "anthropic",
		}, nil

	default:
		endpoint := fmt.Sprintf("%s/chat/completions", baseURL)
		msgs := make([]map[string]string, 0, len(history)+1)
		if sysPrompt != "" {
			msgs = append(msgs, map[string]string{
				"role":    "system",
				"content": sysPrompt,
			})
		}
		for _, m := range history {
			role := "user"
			if m.Role == "assistant" {
				role = "assistant"
			}
			msgs = append(msgs, map[string]string{
				"role":    role,
				"content": m.Content,
			})
		}
		payload := map[string]any{
			"model":       model,
			"temperature": temperature,
			"messages":    msgs,
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return RequestSpec{}, err
		}
		headers := map[string]string{
			"Content-Type": "application/json",
		}
		if apiKey != "" {
			headers["Authorization"] = "Bearer " + apiKey
		}
		if provider == ProviderOpenRouter {
			headers["HTTP-Referer"] = "https://github.com/olshhhh/kite-agent"
			headers["X-Title"] = "Kite Agent"
		}
		return RequestSpec{
			URL:      endpoint,
			Headers:  headers,
			Body:     raw,
			Protocol: "openai",
		}, nil
	}
}

func ParseResponse(protocol string, body []byte) (string, error) {
	switch protocol {
	case "gemini":
		var resp struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return "", fmt.Errorf("respuesta inválida de Gemini: %w", err)
		}
		if len(resp.Candidates) == 0 {
			return "", errors.New("Gemini no devolvió candidatos de respuesta")
		}
		var parts []string
		for _, p := range resp.Candidates[0].Content.Parts {
			if strings.TrimSpace(p.Text) != "" {
				parts = append(parts, p.Text)
			}
		}
		out := strings.TrimSpace(strings.Join(parts, "\n"))
		if out == "" {
			return "", errors.New("Gemini devolvió una respuesta vacía")
		}
		return out, nil

	case "anthropic":
		var resp struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return "", fmt.Errorf("respuesta inválida de Anthropic: %w", err)
		}
		var parts []string
		for _, block := range resp.Content {
			if (block.Type == "" || block.Type == "text") && strings.TrimSpace(block.Text) != "" {
				parts = append(parts, block.Text)
			}
		}
		out := strings.TrimSpace(strings.Join(parts, "\n"))
		if out == "" {
			return "", errors.New("Anthropic Claude devolvió una respuesta vacía")
		}
		return out, nil

	default:
		var resp struct {
			Choices []struct {
				Message struct {
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return "", fmt.Errorf("respuesta inválida del servidor OpenAI-compatible: %w", err)
		}
		if len(resp.Choices) == 0 {
			return "", errors.New("el proveedor no devolvió opciones en choices")
		}
		rawContent := bytes.TrimSpace(resp.Choices[0].Message.Content)
		if len(rawContent) == 0 || bytes.Equal(rawContent, []byte("null")) {
			return "", errors.New("el proveedor devolvió contenido vacío")
		}
		var textStr string
		if err := json.Unmarshal(rawContent, &textStr); err == nil {
			out := strings.TrimSpace(textStr)
			if out == "" {
				return "", errors.New("el proveedor devolvió texto vacío")
			}
			return out, nil
		}
		var multiParts []struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(rawContent, &multiParts); err == nil {
			var parts []string
			for _, p := range multiParts {
				if strings.TrimSpace(p.Text) != "" {
					parts = append(parts, p.Text)
				}
			}
			out := strings.TrimSpace(strings.Join(parts, "\n"))
			if out != "" {
				return out, nil
			}
		}
		return "", errors.New("no se pudo extraer texto del mensaje de respuesta")
	}
}

func FormatHTTPError(status int, body []byte) string {
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
		Detail  string `json:"detail"`
	}
	detail := ""
	if json.Unmarshal(body, &parsed) == nil {
		switch {
		case strings.TrimSpace(parsed.Error.Message) != "":
			detail = strings.TrimSpace(parsed.Error.Message)
		case strings.TrimSpace(parsed.Message) != "":
			detail = strings.TrimSpace(parsed.Message)
		case strings.TrimSpace(parsed.Detail) != "":
			detail = strings.TrimSpace(parsed.Detail)
		}
	}
	if detail == "" {
		raw := strings.TrimSpace(string(body))
		if len(raw) > 220 {
			raw = raw[:220] + "..."
		}
		detail = raw
	}

	hint := ""
	switch status {
	case 401:
		hint = "API key inválida o no autorizada"
	case 403:
		hint = "acceso denegado o permisos insuficientes"
	case 404:
		hint = "modelo o endpoint no encontrado"
	case 429:
		hint = "límite de uso o cuota excedida"
	case 500, 502, 503, 504:
		hint = "error temporal en el servidor del proveedor"
	default:
		hint = "error en la solicitud HTTP"
	}

	if detail != "" {
		return fmt.Sprintf("HTTP %d (%s): %s", status, hint, detail)
	}
	return fmt.Sprintf("HTTP %d (%s)", status, hint)
}

func SendRequest(
	provider ProviderID,
	cfg ProviderConfig,
	systemPrompt string,
	temperature float64,
	history []ChatMessage,
) (string, error) {
	spec, err := BuildRequest(provider, cfg, systemPrompt, temperature, history)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest(http.MethodPost, spec.URL, bytes.NewReader(spec.Body))
	if err != nil {
		return "", fmt.Errorf("error creando petición HTTP: %w", err)
	}
	for k, v := range spec.Headers {
		req.Header.Set(k, v)
	}

	resp, err := sharedHTTPClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("no se pudo conectar con %s: %w", GetProviderMeta(provider).Name, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", fmt.Errorf("error leyendo respuesta del servidor: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", errors.New(FormatHTTPError(resp.StatusCode, body))
	}

	return ParseResponse(spec.Protocol, body)
}

func TestProviderConnection(provider ProviderID, cfg ProviderConfig) (string, error) {
	probe := []ChatMessage{
		{
			ID:        "probe",
			Role:      "user",
			Content:   "Responde únicamente: OK",
			CreatedAt: NowISO(),
		},
	}
	return SendRequest(provider, cfg, "Eres una prueba de conectividad. Responde brevemente.", 0.0, probe)
}
