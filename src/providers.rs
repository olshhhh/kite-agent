use crate::app_state::{ChatMessage, MessageRole, ProviderConfig, ProviderId, TokenUsage};
use serde_json::{json, Value};
use std::time::Duration;

#[derive(Debug, Clone)]
pub struct BuiltHttpRequest {
    pub url: String,
    pub headers: Vec<(String, String)>,
    pub body: Value,
}

#[derive(Debug, Clone)]
pub struct ProviderReply {
    pub content: String,
    pub usage: Option<TokenUsage>,
}

pub fn create_shared_http_agent() -> ureq::Agent {
    ureq::AgentBuilder::new()
        .timeout_connect(Duration::from_secs(15))
        .timeout(Duration::from_secs(120))
        .build()
}

pub fn build_request(
    provider: ProviderId,
    config: &ProviderConfig,
    messages: &[ChatMessage],
    system_prompt: &str,
    temperature: f32,
    max_tokens: u32,
) -> BuiltHttpRequest {
    let base_url = {
        let trimmed = config.base_url.trim().trim_end_matches('/');
        if trimmed.is_empty() {
            provider.default_base_url().to_string()
        } else {
            trimmed.to_string()
        }
    };
    let model = config.effective_model(provider);
    let api_key = config.api_key.trim();

    let conv: Vec<(MessageRole, &str)> = messages
        .iter()
        .filter(|m| !m.error && matches!(m.role, MessageRole::User | MessageRole::Assistant))
        .map(|m| (m.role, m.content.as_str()))
        .collect();

    match provider {
        ProviderId::Anthropic => {
            let msgs: Vec<Value> = conv
                .iter()
                .map(|(role, content)| {
                    json!({
                        "role": if *role == MessageRole::Assistant { "assistant" } else { "user" },
                        "content": content
                    })
                })
                .collect();

            let mut body = json!({
                "model": model,
                "max_tokens": max_tokens,
                "temperature": temperature,
                "messages": msgs,
            });

            if !system_prompt.trim().is_empty() {
                body["system"] = json!(system_prompt.trim());
            }

            BuiltHttpRequest {
                url: format!("{base_url}/messages"),
                headers: vec![
                    ("Content-Type".into(), "application/json".into()),
                    ("x-api-key".into(), api_key.into()),
                    ("anthropic-version".into(), "2023-06-01".into()),
                ],
                body,
            }
        }
        ProviderId::Google => {
            let contents: Vec<Value> = conv
                .iter()
                .map(|(role, content)| {
                    json!({
                        "role": if *role == MessageRole::Assistant { "model" } else { "user" },
                        "parts": [{ "text": content }]
                    })
                })
                .collect();

            let mut body = json!({
                "contents": contents,
                "generationConfig": {
                    "temperature": temperature,
                    "maxOutputTokens": max_tokens,
                }
            });

            if !system_prompt.trim().is_empty() {
                body["systemInstruction"] = json!({
                    "parts": [{ "text": system_prompt.trim() }]
                });
            }

            BuiltHttpRequest {
                url: format!("{base_url}/models/{model}:generateContent?key={api_key}"),
                headers: vec![("Content-Type".into(), "application/json".into())],
                body,
            }
        }
        _ => {
            let mut headers = vec![("Content-Type".into(), "application/json".into())];
            if !api_key.is_empty() {
                headers.push(("Authorization".into(), format!("Bearer {api_key}")));
            } else if provider == ProviderId::Ollama {
                headers.push(("Authorization".into(), "Bearer ollama".into()));
            }
            if provider == ProviderId::OpenRouter {
                headers.push(("HTTP-Referer".into(), "https://kiteagent.local".into()));
                headers.push(("X-Title".into(), "Kite Agent".into()));
            }

            let mut msgs: Vec<Value> = Vec::with_capacity(conv.len() + 1);
            if !system_prompt.trim().is_empty() {
                msgs.push(json!({ "role": "system", "content": system_prompt.trim() }));
            }
            for (role, content) in conv {
                msgs.push(json!({
                    "role": if role == MessageRole::Assistant { "assistant" } else { "user" },
                    "content": content
                }));
            }

            let is_o_series = provider == ProviderId::OpenAi && model.starts_with('o');
            let mut body = json!({
                "model": model,
                "messages": msgs,
            });
            if !is_o_series {
                body["temperature"] = json!(temperature);
                body["max_tokens"] = json!(max_tokens);
            }

            BuiltHttpRequest {
                url: format!("{base_url}/chat/completions"),
                headers,
                body,
            }
        }
    }
}

pub fn parse_response(provider: ProviderId, json: &Value) -> ProviderReply {
    match provider {
        ProviderId::Anthropic => {
            let mut text = String::new();
            if let Some(blocks) = json.get("content").and_then(|v| v.as_array()) {
                for b in blocks {
                    if let Some(t) = b.get("text").and_then(|v| v.as_str()) {
                        text.push_str(t);
                    }
                }
            }
            let usage = json.get("usage").map(|u| TokenUsage {
                input_tokens: u.get("input_tokens").and_then(|v| v.as_u64()),
                output_tokens: u.get("output_tokens").and_then(|v| v.as_u64()),
            });
            let trimmed = text.trim();
            ProviderReply {
                content: if trimmed.is_empty() {
                    "(Respuesta vacía del modelo)".into()
                } else {
                    trimmed.into()
                },
                usage,
            }
        }
        ProviderId::Google => {
            let mut text = String::new();
            if let Some(parts) = json
                .get("candidates")
                .and_then(|c| c.as_array())
                .and_then(|arr| arr.first())
                .and_then(|first| first.get("content"))
                .and_then(|c| c.get("parts"))
                .and_then(|p| p.as_array())
            {
                for p in parts {
                    if let Some(t) = p.get("text").and_then(|v| v.as_str()) {
                        text.push_str(t);
                    }
                }
            }
            let usage = json.get("usageMetadata").map(|u| TokenUsage {
                input_tokens: u.get("promptTokenCount").and_then(|v| v.as_u64()),
                output_tokens: u.get("candidatesTokenCount").and_then(|v| v.as_u64()),
            });
            let trimmed = text.trim();
            ProviderReply {
                content: if trimmed.is_empty() {
                    "(Respuesta vacía del modelo)".into()
                } else {
                    trimmed.into()
                },
                usage,
            }
        }
        _ => {
            let mut text = String::new();
            if let Some(content) = json
                .get("choices")
                .and_then(|c| c.as_array())
                .and_then(|arr| arr.first())
                .and_then(|first| first.get("message"))
                .and_then(|m| m.get("content"))
            {
                if let Some(s) = content.as_str() {
                    text.push_str(s);
                } else if let Some(arr) = content.as_array() {
                    for part in arr {
                        if let Some(t) = part.get("text").and_then(|v| v.as_str()) {
                            text.push_str(t);
                        }
                    }
                }
            }
            let usage = json.get("usage").map(|u| TokenUsage {
                input_tokens: u.get("prompt_tokens").and_then(|v| v.as_u64()),
                output_tokens: u.get("completion_tokens").and_then(|v| v.as_u64()),
            });
            let trimmed = text.trim();
            ProviderReply {
                content: if trimmed.is_empty() {
                    "(Respuesta vacía del modelo)".into()
                } else {
                    trimmed.into()
                },
                usage,
            }
        }
    }
}

pub fn format_http_error(status: u16, raw_body: &str) -> String {
    let detail = serde_json::from_str::<Value>(raw_body)
        .ok()
        .and_then(|v| {
            v.get("error")
                .and_then(|e| {
                    e.as_str()
                        .map(|s| s.to_string())
                        .or_else(|| e.get("message").and_then(|m| m.as_str()).map(|s| s.to_string()))
                })
                .or_else(|| v.get("message").and_then(|m| m.as_str()).map(|s| s.to_string()))
        })
        .unwrap_or_else(|| raw_body.chars().take(200).collect());

    match status {
        401 | 403 => format!("Clave API inválida o sin permisos ({status}). {detail}"),
        404 => format!("Modelo o URL no encontrada (404). {detail}"),
        429 => format!("Límite de peticiones alcanzado (429). {detail}"),
        500..=599 => format!("Error temporal del servidor ({status}). {detail}"),
        _ => {
            if detail.is_empty() {
                format!("Error HTTP {status} del proveedor.")
            } else {
                format!("Error HTTP {status}: {detail}")
            }
        }
    }
}

pub fn send_request(
    agent: &ureq::Agent,
    provider: ProviderId,
    config: &ProviderConfig,
    messages: &[ChatMessage],
    system_prompt: &str,
    temperature: f32,
    max_tokens: u32,
) -> Result<ProviderReply, String> {
    let built = build_request(
        provider,
        config,
        messages,
        system_prompt,
        temperature,
        max_tokens,
    );

    let mut req = agent.post(&built.url);
    for (k, v) in &built.headers {
        req = req.set(k, v);
    }

    match req.send_json(built.body) {
        Ok(resp) => {
            let body_str = resp
                .into_string()
                .map_err(|e| format!("Error leyendo respuesta: {e}"))?;
            let parsed: Value = serde_json::from_str(&body_str)
                .map_err(|e| format!("Respuesta JSON inválida: {e}"))?;
            Ok(parse_response(provider, &parsed))
        }
        Err(ureq::Error::Status(code, resp)) => {
            let body_str = resp.into_string().unwrap_or_default();
            Err(format_http_error(code, &body_str))
        }
        Err(ureq::Error::Transport(t)) => {
            Err(format!("Error de red al conectar con {}: {}", provider.short_name(), t))
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::app_state::now_millis;

    #[test]
    fn test_build_and_parse_providers() {
        let mut cfg = ProviderConfig::default_for(ProviderId::Google);
        cfg.api_key = "AIzaTest".into();

        let msgs = vec![
            ChatMessage {
                id: "1".into(),
                role: MessageRole::User,
                content: "Hola".into(),
                created_at: now_millis(),
                provider_id: None,
                model: None,
                usage: None,
                error: false,
            },
            ChatMessage {
                id: "2".into(),
                role: MessageRole::Assistant,
                content: "Hola!".into(),
                created_at: now_millis(),
                provider_id: Some(ProviderId::Google),
                model: Some("gemini-2.5-flash".into()),
                usage: None,
                error: false,
            },
        ];

        let req = build_request(ProviderId::Google, &cfg, &msgs, "Breve", 0.5, 512);
        assert!(req.url.contains("gemini-2.5-flash:generateContent?key=AIzaTest"));
        assert_eq!(req.body["contents"][1]["role"], "model");

        let reply = parse_response(
            ProviderId::Google,
            &json!({
                "candidates": [{ "content": { "parts": [{ "text": "Respuesta nativa" }] } }],
                "usageMetadata": { "promptTokenCount": 5, "candidatesTokenCount": 2 }
            }),
        );
        assert_eq!(reply.content, "Respuesta nativa");
        assert_eq!(reply.usage.unwrap().output_tokens, Some(2));
    }
}
