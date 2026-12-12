use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;
use std::time::{SystemTime, UNIX_EPOCH};

#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Hash, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum ProviderId {
    Google,
    OpenAi,
    Anthropic,
    OpenRouter,
    Groq,
    DeepSeek,
    Ollama,
    Custom,
}

impl ProviderId {
    pub const ALL: [ProviderId; 8] = [
        ProviderId::Google,
        ProviderId::OpenAi,
        ProviderId::Anthropic,
        ProviderId::OpenRouter,
        ProviderId::Groq,
        ProviderId::DeepSeek,
        ProviderId::Ollama,
        ProviderId::Custom,
    ];

    pub fn index(self) -> usize {
        Self::ALL.iter().position(|&p| p == self).unwrap_or(0)
    }

    pub fn from_index(idx: usize) -> Self {
        Self::ALL.get(idx).copied().unwrap_or(ProviderId::Google)
    }

    pub fn display_name(self) -> &'static str {
        match self {
            ProviderId::Google => "Google AI Studio (Gemini)",
            ProviderId::OpenAi => "OpenAI",
            ProviderId::Anthropic => "Anthropic Claude",
            ProviderId::OpenRouter => "OpenRouter",
            ProviderId::Groq => "Groq",
            ProviderId::DeepSeek => "DeepSeek",
            ProviderId::Ollama => "Ollama (Local)",
            ProviderId::Custom => "Personalizado (OpenAI API)",
        }
    }

    pub fn short_name(self) -> &'static str {
        match self {
            ProviderId::Google => "Gemini",
            ProviderId::OpenAi => "OpenAI",
            ProviderId::Anthropic => "Claude",
            ProviderId::OpenRouter => "OpenRouter",
            ProviderId::Groq => "Groq",
            ProviderId::DeepSeek => "DeepSeek",
            ProviderId::Ollama => "Ollama",
            ProviderId::Custom => "Personalizado",
        }
    }

    pub fn requires_api_key(self) -> bool {
        !matches!(self, ProviderId::Ollama | ProviderId::Custom)
    }

    pub fn default_base_url(self) -> &'static str {
        match self {
            ProviderId::Google => "https://generativelanguage.googleapis.com/v1beta",
            ProviderId::OpenAi => "https://api.openai.com/v1",
            ProviderId::Anthropic => "https://api.anthropic.com/v1",
            ProviderId::OpenRouter => "https://openrouter.ai/api/v1",
            ProviderId::Groq => "https://api.groq.com/openai/v1",
            ProviderId::DeepSeek => "https://api.deepseek.com/v1",
            ProviderId::Ollama => "http://localhost:11434/v1",
            ProviderId::Custom => "http://localhost:1234/v1",
        }
    }

    pub fn default_models(self) -> &'static [&'static str] {
        match self {
            ProviderId::Google => &["gemini-2.5-flash", "gemini-2.5-pro", "gemini-2.0-flash"],
            ProviderId::OpenAi => &["gpt-4o-mini", "gpt-4o", "gpt-4.1-mini", "o3-mini"],
            ProviderId::Anthropic => &[
                "claude-sonnet-4-20250514",
                "claude-3-7-sonnet-latest",
                "claude-3-5-haiku-latest",
            ],
            ProviderId::OpenRouter => &[
                "openai/gpt-4o-mini",
                "anthropic/claude-3.5-sonnet",
                "google/gemini-2.5-flash",
                "meta-llama/llama-3.3-70b-instruct",
            ],
            ProviderId::Groq => &[
                "llama-3.3-70b-versatile",
                "llama-3.1-8b-instant",
                "mixtral-8x7b-32768",
            ],
            ProviderId::DeepSeek => &["deepseek-chat", "deepseek-reasoner"],
            ProviderId::Ollama => &["llama3.2", "qwen2.5:7b", "mistral", "gemma2:2b"],
            ProviderId::Custom => &["local-model"],
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ProviderConfig {
    pub api_key: String,
    pub base_url: String,
    pub model: String,
    #[serde(default)]
    pub custom_model: String,
}

impl ProviderConfig {
    pub fn default_for(provider: ProviderId) -> Self {
        Self {
            api_key: String::new(),
            base_url: provider.default_base_url().to_string(),
            model: provider.default_models()[0].to_string(),
            custom_model: String::new(),
        }
    }

    pub fn effective_model(&self, provider: ProviderId) -> String {
        let custom = self.custom_model.trim();
        if !custom.is_empty() {
            return custom.to_string();
        }
        let m = self.model.trim();
        if !m.is_empty() {
            return m.to_string();
        }
        provider.default_models()[0].to_string()
    }

    pub fn is_configured(&self, provider: ProviderId) -> bool {
        if !provider.requires_api_key() {
            return !self.base_url.trim().is_empty();
        }
        !self.api_key.trim().is_empty()
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum MessageRole {
    User,
    Assistant,
    System,
}

#[derive(Debug, Clone, Default, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct TokenUsage {
    pub input_tokens: Option<u64>,
    pub output_tokens: Option<u64>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ChatMessage {
    pub id: String,
    pub role: MessageRole,
    pub content: String,
    pub created_at: u64,
    #[serde(default)]
    pub provider_id: Option<ProviderId>,
    #[serde(default)]
    pub model: Option<String>,
    #[serde(default)]
    pub usage: Option<TokenUsage>,
    #[serde(default)]
    pub error: bool,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ChatSession {
    pub id: String,
    pub title: String,
    pub created_at: u64,
    pub updated_at: u64,
    pub provider_id: ProviderId,
    pub model: String,
    pub messages: Vec<ChatMessage>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct AgentSettings {
    pub active_provider: ProviderId,
    pub providers: BTreeMap<ProviderId, ProviderConfig>,
    pub system_prompt: String,
    pub agent_preset_index: usize,
    pub temperature: f32,
    pub max_tokens: u32,
    pub max_context_messages: usize,
    pub dark_theme: bool,
    pub lightweight_mode: bool,
    pub portable_mode: bool,
}

pub const AGENT_PRESETS: &[(&str, &str)] = &[
    (
        "Asistente General",
        "Eres un asistente de IA claro, directo y preciso. Responde en el idioma del usuario y prioriza soluciones prácticas.",
    ),
    (
        "Programador Senior",
        "Eres un ingeniero de software senior especializado en Rust, Windows y código eficiente. Entrega soluciones limpias y listas para usar.",
    ),
    (
        "Analista Conciso",
        "Resume la información con rigor y brevedad. Usa listas cortas y evita texto innecesario.",
    ),
    (
        "Redactor y Editor",
        "Ayudas a redactar, corregir y estructurar textos profesionales manteniendo claridad y buena organización.",
    ),
];

impl Default for AgentSettings {
    fn default() -> Self {
        let mut providers = BTreeMap::new();
        for p in ProviderId::ALL {
            providers.insert(p, ProviderConfig::default_for(p));
        }
        Self {
            active_provider: ProviderId::Google,
            providers,
            system_prompt: AGENT_PRESETS[0].1.to_string(),
            agent_preset_index: 0,
            temperature: 0.7,
            max_tokens: 2048,
            max_context_messages: 16,
            dark_theme: false,
            lightweight_mode: true,
            portable_mode: true,
        }
    }
}

impl AgentSettings {
    pub fn ensure_all_providers(&mut self) {
        for p in ProviderId::ALL {
            self.providers
                .entry(p)
                .or_insert_with(|| ProviderConfig::default_for(p));
        }
        self.temperature = self.temperature.clamp(0.0, 2.0);
        self.max_tokens = self.max_tokens.clamp(128, 32768);
        self.max_context_messages = self.max_context_messages.clamp(2, 100);
    }

    pub fn active_config(&self) -> ProviderConfig {
        self.providers
            .get(&self.active_provider)
            .cloned()
            .unwrap_or_else(|| ProviderConfig::default_for(self.active_provider))
    }
}

pub fn now_millis() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|d| d.as_millis() as u64)
        .unwrap_or(0)
}

pub fn create_id(prefix: &str) -> String {
    static COUNTER: std::sync::atomic::AtomicU64 = std::sync::atomic::AtomicU64::new(1);
    let seq = COUNTER.fetch_add(1, std::sync::atomic::Ordering::Relaxed);
    format!("{prefix}_{}_{}", now_millis(), seq)
}

pub fn create_new_chat(provider: ProviderId, model: &str) -> ChatSession {
    let ts = now_millis();
    ChatSession {
        id: create_id("chat"),
        title: "Nuevo chat".to_string(),
        created_at: ts,
        updated_at: ts,
        provider_id: provider,
        model: model.to_string(),
        messages: Vec::new(),
    }
}

pub fn derive_chat_title(prompt: &str) -> String {
    let cleaned: String = prompt.split_whitespace().collect::<Vec<_>>().join(" ");
    if cleaned.is_empty() {
        return "Nuevo chat".to_string();
    }
    let char_count = cleaned.chars().count();
    if char_count <= 44 {
        return cleaned;
    }
    let truncated: String = cleaned.chars().take(41).collect();
    format!("{}...", truncated.trim_end())
}

pub fn slice_context_window(messages: &[ChatMessage], limit: usize) -> Vec<ChatMessage> {
    let safe_limit = limit.clamp(1, 100);
    let valid: Vec<ChatMessage> = messages.iter().filter(|m| !m.error).cloned().collect();
    if valid.len() <= safe_limit {
        return valid;
    }
    valid[valid.len() - safe_limit..].to_vec()
}

pub fn filter_chat_indices(chats: &[ChatSession], query: &str) -> Vec<usize> {
    let q = query.trim().to_lowercase();
    if q.is_empty() {
        return (0..chats.len()).collect();
    }
    chats
        .iter()
        .enumerate()
        .filter(|(_, c)| {
            c.title.to_lowercase().contains(&q)
                || c.messages
                    .iter()
                    .any(|m| m.content.to_lowercase().contains(&q))
        })
        .map(|(i, _)| i)
        .collect()
}

/// Formats a chat session into Windows CRLF plain text optimized with preallocated capacity.
/// In lightweight mode, renders only the most recent 40 messages to keep old CPUs & GDI fast.
pub fn format_conversation_text(
    chat: &ChatSession,
    lightweight_mode: bool,
    active_provider: ProviderId,
    active_model: &str,
) -> String {
    if chat.messages.is_empty() {
        return format!(
            "Espacio de trabajo listo.\r\n\r\nProveedor activo: {} ({})\r\n\r\nEscribe tu mensaje abajo y presiona Enter para conversar (Shift+Enter para nueva línea).\r\nSi aún no ingresaste tu API key, abre la pestaña \"Proveedores / API Keys\".",
            active_provider.display_name(),
            active_model
        );
    }

    let max_render = if lightweight_mode { 40 } else { chat.messages.len() };
    let start_idx = chat.messages.len().saturating_sub(max_render);
    let slice = &chat.messages[start_idx..];

    let estimated_len: usize = slice.iter().map(|m| m.content.len() + 64).sum();
    let mut out = String::with_capacity(estimated_len + 128);

    if start_idx > 0 {
        out.push_str(&format!(
            "[Modo Ultra Ligero: mostrando los últimos {} de {} mensajes]\r\n\r\n",
            slice.len(),
            chat.messages.len()
        ));
    }

    for (idx, msg) in slice.iter().enumerate() {
        if idx > 0 {
            out.push_str("\r\n\r\n----------------------------------------\r\n\r\n");
        }
        match msg.role {
            MessageRole::User => out.push_str("Tú:\r\n"),
            MessageRole::Assistant => {
                if msg.error {
                    out.push_str("Error:\r\n");
                } else {
                    let pname = msg
                        .provider_id
                        .map(|p| p.short_name())
                        .unwrap_or("Agente");
                    if let Some(model) = &msg.model {
                        out.push_str(&format!("{pname} ({model}):\r\n"));
                    } else {
                        out.push_str(&format!("{pname}:\r\n"));
                    }
                }
            }
            MessageRole::System => out.push_str("Sistema:\r\n"),
        }

        // Convert lone \n into \r\n for native Win32 EDIT control rendering
        for line in msg.content.split('\n') {
            out.push_str(line.trim_end_matches('\r'));
            out.push_str("\r\n");
        }
        if let Some(usage) = &msg.usage {
            if let Some(out_tok) = usage.output_tokens {
                out.push_str(&format!("[{} tokens generados]", out_tok));
            }
        }
    }

    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_derive_title_and_context_slice() {
        assert_eq!(derive_chat_title("   "), "Nuevo chat");
        assert_eq!(derive_chat_title("Hola mundo"), "Hola mundo");
        let long = "a".repeat(60);
        let derived = derive_chat_title(&long);
        assert!(derived.ends_with("..."));
        assert!(derived.chars().count() <= 44);

        let msgs = vec![
            ChatMessage {
                id: "1".into(),
                role: MessageRole::User,
                content: "uno".into(),
                created_at: 1,
                provider_id: None,
                model: None,
                usage: None,
                error: false,
            },
            ChatMessage {
                id: "2".into(),
                role: MessageRole::Assistant,
                content: "fallo".into(),
                created_at: 2,
                provider_id: None,
                model: None,
                usage: None,
                error: true,
            },
            ChatMessage {
                id: "3".into(),
                role: MessageRole::User,
                content: "dos".into(),
                created_at: 3,
                provider_id: None,
                model: None,
                usage: None,
                error: false,
            },
        ];
        let sliced = slice_context_window(&msgs, 2);
        assert_eq!(sliced.len(), 2);
        assert_eq!(sliced[0].id, "1");
        assert_eq!(sliced[1].id, "3");
    }

    #[test]
    fn test_filter_chat_indices_and_crlf_render() {
        let mut c1 = create_new_chat(ProviderId::Google, "gemini-2.5-flash");
        c1.title = "Rust Win32".into();
        c1.messages.push(ChatMessage {
            id: "m1".into(),
            role: MessageRole::User,
            content: "linea 1\nlinea 2".into(),
            created_at: 10,
            provider_id: None,
            model: None,
            usage: None,
            error: false,
        });
        let c2 = create_new_chat(ProviderId::OpenAi, "gpt-4o-mini");

        let chats = vec![c1.clone(), c2];
        assert_eq!(filter_chat_indices(&chats, "win32"), vec![0]);

        let rendered = format_conversation_text(&c1, true, ProviderId::Google, "gemini-2.5-flash");
        assert!(rendered.contains("linea 1\r\nlinea 2\r\n"));
    }
}
