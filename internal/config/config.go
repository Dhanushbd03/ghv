package config

import (
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config stores optional user preferences from ~/.config/ghv/config.toml.
type Config struct {
	Theme            string `toml:"theme"`             // "dark" (default), "light", "hc"
	DiffMode         string `toml:"diff_mode"`         // "split" (default), "unified"
	Icons            string `toml:"icons"`             // "unicode" (default), "nerd"
	TabWidth         int    `toml:"tab_width"`         // default 4
	SidebarWidth     int    `toml:"sidebar_width"`     // default 30
	IgnoreWhitespace bool   `toml:"ignore_whitespace"` // default false
}

// Default returns sensible VS Code-like defaults.
func Default() Config {
	return Config{
		Theme:        "dark",
		DiffMode:     "split",
		Icons:        "unicode",
		TabWidth:     4,
		SidebarWidth: 30,
	}
}

// Load reads ~/.config/ghv/config.toml if present, otherwise returns defaults.
func Load() Config {
	cfg := Default()
	dir, err := os.UserConfigDir()
	if err != nil {
		return cfg
	}
	p := filepath.Join(dir, "ghv", "config.toml")
	data, err := os.ReadFile(p)
	if err != nil {
		return cfg
	}
	_ = toml.Unmarshal(data, &cfg)
	if cfg.TabWidth <= 0 {
		cfg.TabWidth = 4
	}
	if cfg.SidebarWidth < 18 {
		cfg.SidebarWidth = 30
	}
	return cfg
}
