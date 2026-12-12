use crate::app_state::{now_millis, AgentSettings, ChatSession, ProviderId};
use serde::{Deserialize, Serialize};
use std::fs::{self, File};
use std::io::{BufReader, BufWriter};
use std::path::{Path, PathBuf};

#[derive(Debug, Clone)]
pub struct StorageInfo {
    pub mode_label: &'static str,
    pub data_dir: PathBuf,
    pub total_bytes: u64,
}

#[derive(Debug, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct ExportBundle {
    pub version: u32,
    pub exported_at: u64,
    pub app: String,
    pub chats: Vec<ChatSession>,
    pub settings: Option<AgentSettings>,
}

fn portable_dir_beside_exe() -> Option<PathBuf> {
    let exe = std::env::current_exe().ok()?;
    let parent = exe.parent()?;
    Some(parent.join("kite-data"))
}

fn fallback_appdata_dir() -> PathBuf {
    if let Some(local) = std::env::var_os("LOCALAPPDATA") {
        return PathBuf::from(local).join("KiteAgent");
    }
    if let Some(home) = std::env::var_os("HOME") {
        return PathBuf::from(home).join(".kite-agent");
    }
    PathBuf::from("kite-data")
}

fn is_dir_writable(dir: &Path) -> bool {
    if fs::create_dir_all(dir).is_err() {
        return false;
    }
    let probe = dir.join(".write_probe");
    if fs::write(&probe, b"1").is_ok() {
        let _ = fs::remove_file(&probe);
        true
    } else {
        false
    }
}

pub fn resolve_data_dir(prefer_portable: bool) -> (PathBuf, &'static str) {
    if prefer_portable {
        if let Some(portable) = portable_dir_beside_exe() {
            if is_dir_writable(&portable) {
                return (portable, "Portable Zero-Install (./kite-data/)");
            }
        }
    }
    let appdata = fallback_appdata_dir();
    let _ = fs::create_dir_all(&appdata);
    (appdata, "AppData del usuario")
}

fn read_portable_preference() -> bool {
    if let Some(portable) = portable_dir_beside_exe() {
        let settings_path = portable.join("settings.json");
        if settings_path.exists() {
            if let Ok(file) = File::open(settings_path) {
                if let Ok(s) = serde_json::from_reader::<_, AgentSettings>(BufReader::new(file)) {
                    return s.portable_mode;
                }
            }
            return true;
        }
    }
    let app_settings = fallback_appdata_dir().join("settings.json");
    if app_settings.exists() {
        if let Ok(file) = File::open(app_settings) {
            if let Ok(s) = serde_json::from_reader::<_, AgentSettings>(BufReader::new(file)) {
                return s.portable_mode;
            }
        }
    }
    true
}

fn atomic_write_json<T: Serialize>(path: &Path, value: &T) -> Result<(), String> {
    let tmp = path.with_extension("json.tmp");
    {
        let file = File::create(&tmp).map_err(|e| format!("Error creando archivo: {e}"))?;
        let writer = BufWriter::new(file);
        // Compact JSON reduces disk I/O & size on slow HDDs and USB drives
        serde_json::to_writer(writer, value)
            .map_err(|e| format!("Error serializando JSON: {e}"))?;
    }
    fs::rename(&tmp, path).map_err(|e| format!("Error guardando en disco: {e}"))
}

fn file_size(path: &Path) -> u64 {
    fs::metadata(path).map(|m| m.len()).unwrap_or(0)
}

pub fn load_workspace() -> (Vec<ChatSession>, AgentSettings, StorageInfo) {
    let prefer_portable = read_portable_preference();
    let (dir, mode_label) = resolve_data_dir(prefer_portable);

    let settings_path = dir.join("settings.json");
    let chats_path = dir.join("chats.json");

    let mut settings = if settings_path.exists() {
        File::open(&settings_path)
            .ok()
            .and_then(|f| serde_json::from_reader::<_, AgentSettings>(BufReader::new(f)).ok())
            .unwrap_or_default()
    } else {
        AgentSettings::default()
    };
    settings.ensure_all_providers();

    let mut chats: Vec<ChatSession> = if chats_path.exists() {
        File::open(&chats_path)
            .ok()
            .and_then(|f| serde_json::from_reader::<_, Vec<ChatSession>>(BufReader::new(f)).ok())
            .unwrap_or_default()
    } else {
        Vec::new()
    };

    chats.sort_by(|a, b| b.updated_at.cmp(&a.updated_at));
    let total_bytes = file_size(&settings_path) + file_size(&chats_path);

    (
        chats,
        settings,
        StorageInfo {
            mode_label,
            data_dir: dir,
            total_bytes,
        },
    )
}

pub fn save_chats(chats: &[ChatSession], portable_mode: bool) -> Result<StorageInfo, String> {
    let (dir, mode_label) = resolve_data_dir(portable_mode);
    let chats_path = dir.join("chats.json");
    atomic_write_json(&chats_path, &chats)?;
    let total_bytes = file_size(&chats_path) + file_size(&dir.join("settings.json"));
    Ok(StorageInfo {
        mode_label,
        data_dir: dir,
        total_bytes,
    })
}

pub fn save_settings(settings: &AgentSettings) -> Result<StorageInfo, String> {
    let (dir, mode_label) = resolve_data_dir(settings.portable_mode);
    let settings_path = dir.join("settings.json");
    atomic_write_json(&settings_path, settings)?;
    let total_bytes = file_size(&settings_path) + file_size(&dir.join("chats.json"));
    Ok(StorageInfo {
        mode_label,
        data_dir: dir,
        total_bytes,
    })
}

pub fn export_backup(
    path: &Path,
    chats: &[ChatSession],
    settings: &AgentSettings,
    include_keys: bool,
) -> Result<(), String> {
    let mut safe_settings = settings.clone();
    if !include_keys {
        for p in ProviderId::ALL {
            if let Some(cfg) = safe_settings.providers.get_mut(&p) {
                cfg.api_key.clear();
            }
        }
    }

    let bundle = ExportBundle {
        version: 1,
        exported_at: now_millis(),
        app: "Kite Agent".into(),
        chats: chats.to_vec(),
        settings: Some(safe_settings),
    };

    let file = File::create(path).map_err(|e| format!("No se pudo crear respaldo: {e}"))?;
    serde_json::to_writer_pretty(BufWriter::new(file), &bundle)
        .map_err(|e| format!("Error exportando respaldo: {e}"))
}

pub fn import_backup(
    path: &Path,
    existing_chats: &[ChatSession],
) -> Result<(Vec<ChatSession>, Option<AgentSettings>), String> {
    let file = File::open(path).map_err(|e| format!("No se pudo abrir el archivo: {e}"))?;
    let bundle: ExportBundle = serde_json::from_reader(BufReader::new(file))
        .map_err(|e| format!("Formato de respaldo inválido: {e}"))?;

    let mut map: std::collections::HashMap<String, ChatSession> = existing_chats
        .iter()
        .map(|c| (c.id.clone(), c.clone()))
        .collect();

    for c in bundle.chats {
        match map.get(&c.id) {
            Some(prev) if prev.updated_at > c.updated_at => {}
            _ => {
                map.insert(c.id.clone(), c);
            }
        }
    }

    let mut merged: Vec<ChatSession> = map.into_values().collect();
    merged.sort_by(|a, b| b.updated_at.cmp(&a.updated_at));
    Ok((merged, bundle.settings))
}

pub fn format_bytes(bytes: u64) -> String {
    if bytes < 1024 {
        format!("{bytes} B")
    } else if bytes < 1024 * 1024 {
        format!("{:.1} KB", bytes as f64 / 1024.0)
    } else {
        format!("{:.2} MB", bytes as f64 / (1024.0 * 1024.0))
    }
}
