package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultConfig(t *testing.T) {
	cfg := Load("", "")
	if cfg.Preset != "normal" {
		t.Errorf("default preset: got %q, want %q", cfg.Preset, "normal")
	}
	if cfg.BarWidth != 5 {
		t.Errorf("default bar_width: got %d, want 5", cfg.BarWidth)
	}
}

func TestLoadConfigFile(t *testing.T) {
	dir := t.TempDir()
	data := map[string]interface{}{
		"preset":    "compact",
		"bar_width": 7,
		"language":  "ko",
	}
	writeJSON(t, filepath.Join(dir, "config.json"), data)

	cfg := Load(dir, "")
	if cfg.Preset != "compact" {
		t.Errorf("loaded preset: got %q, want %q", cfg.Preset, "compact")
	}
	if cfg.BarWidth != 7 {
		t.Errorf("loaded bar_width: got %d, want 7", cfg.BarWidth)
	}
	if cfg.Language != "ko" {
		t.Errorf("loaded language: got %q, want %q", cfg.Language, "ko")
	}
}

func TestBarWidthClamp(t *testing.T) {
	dir := t.TempDir()

	writeJSON(t, filepath.Join(dir, "config.json"), map[string]interface{}{"bar_width": 100})
	cfg := Load(dir, "")
	if cfg.BarWidth != 10 {
		t.Errorf("clamp upper: got %d, want 10", cfg.BarWidth)
	}

	writeJSON(t, filepath.Join(dir, "config.json"), map[string]interface{}{"bar_width": 1})
	cfg = Load(dir, "")
	if cfg.BarWidth != 3 {
		t.Errorf("clamp lower: got %d, want 3", cfg.BarWidth)
	}
}

func TestBarWidthZero(t *testing.T) {
	dir := t.TempDir()

	// bar_width 0은 "바 없이 %만" 표시하는 특수값이므로 0으로 보존
	writeJSON(t, filepath.Join(dir, "config.json"), map[string]interface{}{"bar_width": 0})
	cfg := Load(dir, "")
	if cfg.BarWidth != 0 {
		t.Errorf("bar_width 0: got %d, want 0 (바 없이 %%만)", cfg.BarWidth)
	}

	// 1~2는 너무 좁아 3으로 상향 (0만 특수값)
	writeJSON(t, filepath.Join(dir, "config.json"), map[string]interface{}{"bar_width": 2})
	cfg = Load(dir, "")
	if cfg.BarWidth != 3 {
		t.Errorf("bar_width 2: got %d, want 3", cfg.BarWidth)
	}

	// 음수는 0(바 없음)으로 정규화
	writeJSON(t, filepath.Join(dir, "config.json"), map[string]interface{}{"bar_width": -1})
	cfg = Load(dir, "")
	if cfg.BarWidth != 0 {
		t.Errorf("bar_width -1: got %d, want 0", cfg.BarWidth)
	}
}

func TestProjectConfigMerge(t *testing.T) {
	globalDir := t.TempDir()
	projectDir := t.TempDir()

	writeJSON(t, filepath.Join(globalDir, "config.json"), map[string]interface{}{
		"preset": "compact",
	})
	writeJSON(t, filepath.Join(projectDir, ".claude-statusline.json"), map[string]interface{}{
		"preset": "detailed",
	})

	cfg := Load(globalDir, projectDir)
	if cfg.Preset != "detailed" {
		t.Errorf("project config should override global: got %q, want %q", cfg.Preset, "detailed")
	}
}

func TestSectionEnabled(t *testing.T) {
	// normal preset: model=true, tokens=false
	cfg := defaultConfig()
	cfg.Preset = "normal"

	if !cfg.IsSectionEnabled("model") {
		t.Error("normal preset: model should be enabled")
	}
	if cfg.IsSectionEnabled("tokens") {
		t.Error("normal preset: tokens should be disabled")
	}

	// sections override should win
	cfg.Sections["tokens"] = true
	if !cfg.IsSectionEnabled("tokens") {
		t.Error("sections override: tokens should be enabled after override")
	}
}

func TestV1ConfigCompat(t *testing.T) {
	cfg := defaultConfig()
	cfg.Preset = "normal"
	cfg.Sections = map[string]bool{
		"rate_limits":  true,
		"duration":     true,
		"vim_mode":     false,
		"api_duration": true,
	}

	// v1 "rate_limits" → v2 "ratelimit"
	if !cfg.IsSectionEnabled("ratelimit") {
		t.Error("v1 alias: rate_limits → ratelimit should be enabled")
	}
	// v1 "duration" → v2 "elapsed"
	if !cfg.IsSectionEnabled("elapsed") {
		t.Error("v1 alias: duration → elapsed should be enabled")
	}
	// v1 "vim_mode" → v2 "vim" (disabled override)
	if cfg.IsSectionEnabled("vim") {
		t.Error("v1 alias: vim_mode → vim should be disabled")
	}
	// v1 "api_duration" → v2 "apiduration"
	if !cfg.IsSectionEnabled("apiduration") {
		t.Error("v1 alias: api_duration → apiduration should be enabled")
	}
}

func TestResolveLanguage(t *testing.T) {
	dir := t.TempDir()

	// auto with 한국어 in settings.json
	writeJSON(t, filepath.Join(dir, "settings.json"), map[string]interface{}{
		"language": "한국어",
	})
	lang := ResolveLanguage("auto", dir)
	if lang != "ko" {
		t.Errorf("ResolveLanguage(auto, 한국어): got %q, want %q", lang, "ko")
	}

	// explicit language overrides settings.json
	lang = ResolveLanguage("ja", dir)
	if lang != "ja" {
		t.Errorf("ResolveLanguage(ja, ...): got %q, want %q", lang, "ja")
	}

	// auto with missing settings.json → en
	emptyDir := t.TempDir()
	lang = ResolveLanguage("auto", emptyDir)
	if lang != "en" {
		t.Errorf("ResolveLanguage(auto, empty): got %q, want %q", lang, "en")
	}
}

// settings.json의 language는 코드가 아니라 언어 이름("japanese" 등)으로 적는다.
func TestResolveLanguageFromSettingsNames(t *testing.T) {
	cases := map[string]string{
		"korean": "ko", "Korean": "ko", "ko-KR": "ko", " ko": "ko", "한국어": "ko", "한국말": "ko",
		"japanese": "ja", "Japanese": "ja", "ja": "ja", "日本語": "ja",
		"chinese": "zh", "Chinese": "zh", "Simplified Chinese": "zh", "zh_TW": "zh", "简体中文": "zh", "Mandarin": "zh", "汉语": "zh",
		"english": "en", "Javanese": "en", "spanish": "en", "": "en",
	}
	for setting, want := range cases {
		dir := t.TempDir()
		writeJSON(t, filepath.Join(dir, "settings.json"), map[string]interface{}{"language": setting})
		if got := ResolveLanguage("auto", dir); got != want {
			t.Errorf("ResolveLanguage(auto, %q): got %q, want %q", setting, got, want)
		}
	}
}

// helper
func writeJSON(t *testing.T, path string, v interface{}) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}
