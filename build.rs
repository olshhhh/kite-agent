fn main() {
    #[cfg(windows)]
    {
        if std::env::var_os("CARGO_CFG_WINDOWS").is_some() {
            embed_manifest::embed_manifest(embed_manifest::new_manifest("KiteAgent"))
                .expect("Failed to embed Windows visual styles & DPI manifest");
        }
    }
    println!("cargo:rerun-if-changed=build.rs");
}
