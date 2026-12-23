package config

import (
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func TestGeneralConfigBlurWebImagesRoundTrip(t *testing.T) {
	resetSiteCatalogForTest(t)

	record, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("load default general config: %v", err)
	}
	if record.BlurWebImages {
		t.Fatalf("expected blur_web_images default false")
	}

	record.BlurWebImages = true
	saved, err := SaveGeneralConfig(record)
	if err != nil {
		t.Fatalf("save general config: %v", err)
	}
	if !saved.BlurWebImages {
		t.Fatalf("expected saved blur_web_images true")
	}

	loaded, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("reload general config: %v", err)
	}
	if !loaded.BlurWebImages {
		t.Fatalf("expected reloaded blur_web_images true")
	}

	cfg := DefaultConfig()
	if err := mergeGeneralConfig(&cfg); err != nil {
		t.Fatalf("merge general config: %v", err)
	}
	if !cfg.General.BlurWebImages {
		t.Fatalf("expected merged config to enable blur_web_images")
	}
}

func TestGeneralConfigDisableCacheRoundTrip(t *testing.T) {
	resetSiteCatalogForTest(t)

	record, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("load default general config: %v", err)
	}
	if record.DisableCache {
		t.Fatalf("expected disable_cache default false")
	}

	record.DisableCache = true
	saved, err := SaveGeneralConfig(record)
	if err != nil {
		t.Fatalf("save general config: %v", err)
	}
	if !saved.DisableCache {
		t.Fatalf("expected saved disable_cache true")
	}

	loaded, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("reload general config: %v", err)
	}
	if !loaded.DisableCache {
		t.Fatalf("expected reloaded disable_cache true")
	}

	cfg := DefaultConfig()
	if err := mergeGeneralConfig(&cfg); err != nil {
		t.Fatalf("merge general config: %v", err)
	}
	if !cfg.General.DisableCache {
		t.Fatalf("expected merged config to disable cache")
	}
}

func TestESJZoneLoginRequiredIsNotForced(t *testing.T) {
	resetSiteCatalogForTest(t)

	cfg := DefaultConfig()
	if cfg.ResolveSiteConfig("esjzone").General.LoginRequired {
		t.Fatalf("expected esjzone default login_required false")
	}

	disabled := false
	item, err := UpsertSiteCatalog("esjzone", SiteCatalogUpdate{LoginRequired: &disabled})
	if err != nil {
		t.Fatalf("update esjzone login_required: %v", err)
	}
	if item.LoginRequired {
		t.Fatalf("expected esjzone site catalog to allow login_required=false")
	}

	if err := mergeSiteCatalog(&cfg); err != nil {
		t.Fatalf("merge site catalog: %v", err)
	}
	if cfg.ResolveSiteConfig("esjzone").General.LoginRequired {
		t.Fatalf("expected merged esjzone config to keep login_required=false")
	}
}

func TestLegacyESJZoneLoginRequirementIsRelaxedWhenNoAuthConfigured(t *testing.T) {
	resetSiteCatalogForTest(t)

	if err := ensureSiteCatalogDB(); err != nil {
		t.Fatalf("ensure site catalog: %v", err)
	}
	if err := siteCatalogDB.Model(&siteCatalogEntry{}).
		Where("key = ?", "esjzone").
		Updates(map[string]any{
			"login_required": true,
			"username":       "",
			"password":       "",
			"cookie":         "",
		}).Error; err != nil {
		t.Fatalf("seed legacy esjzone row: %v", err)
	}
	if err := relaxLegacyESJLoginRequirement(siteCatalogDB); err != nil {
		t.Fatalf("relax legacy esjzone row: %v", err)
	}

	item, err := UpsertSiteCatalog("esjzone", SiteCatalogUpdate{})
	if err != nil {
		t.Fatalf("load esjzone row: %v", err)
	}
	if item.LoginRequired {
		t.Fatalf("expected legacy esjzone login_required to be relaxed")
	}
}

func TestHiddenSiteCatalogRuntimeKnobsDoNotOverrideGeneralWebSettings(t *testing.T) {
	resetSiteCatalogForTest(t)

	general, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("load general config: %v", err)
	}
	general.IncludePicture = false
	general.Workers = 2
	if _, err := SaveGeneralConfig(general); err != nil {
		t.Fatalf("save general config: %v", err)
	}

	enabled := true
	workerLimit := 9
	if _, err := UpsertSiteCatalog("esjzone", SiteCatalogUpdate{
		LoginRequired: &enabled,
		WorkerLimit:   &workerLimit,
		FetchImages:   &enabled,
	}); err != nil {
		t.Fatalf("seed legacy site catalog knobs: %v", err)
	}

	cfg := DefaultConfig()
	if err := mergeGeneralConfig(&cfg); err != nil {
		t.Fatalf("merge general config: %v", err)
	}
	if err := mergeSiteCatalog(&cfg); err != nil {
		t.Fatalf("merge site catalog: %v", err)
	}
	resolved := cfg.ResolveSiteConfig("esjzone")
	if resolved.General.LoginRequired {
		t.Fatalf("expected hidden login_required to stop overriding runtime config")
	}
	if resolved.General.Workers != 2 {
		t.Fatalf("expected general workers to remain 2, got %d", resolved.General.Workers)
	}
	if resolved.General.Output.IncludePicture {
		t.Fatalf("expected general include_picture=false to remain effective")
	}
}

func TestHiddenGeneralRuntimeKnobsNormalizeToDefaults(t *testing.T) {
	resetSiteCatalogForTest(t)

	record, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("load general config: %v", err)
	}
	record.MaxConnections = 99
	record.MaxRPS = 88
	record.RetryTimes = 77
	record.BackoffFactor = 66
	saved, err := SaveGeneralConfig(record)
	if err != nil {
		t.Fatalf("save general config: %v", err)
	}
	defaults := defaultGeneralRecord(DefaultConfig().General)
	if saved.MaxConnections != defaults.MaxConnections || saved.MaxRPS != defaults.MaxRPS || saved.RetryTimes != defaults.RetryTimes || saved.BackoffFactor != defaults.BackoffFactor {
		t.Fatalf("expected hidden runtime knobs to normalize to defaults, got %+v", saved)
	}
}

func resetSiteCatalogForTest(t *testing.T) {
	t.Helper()

	t.Setenv("NOVEL_DL_SITE_DB", filepath.Join(t.TempDir(), "site_catalog.db"))
	siteCatalogDB = nil
	siteCatalogErr = nil
	siteCatalogOnce = sync.Once{}

	t.Cleanup(func() {
		if siteCatalogDB != nil {
			if sqlDB, err := siteCatalogDB.DB(); err == nil {
				_ = sqlDB.Close()
			}
		}
		siteCatalogDB = nil
		siteCatalogErr = nil
		siteCatalogOnce = sync.Once{}
	})
}

func TestGeneralConfigEPUBCSSRoundTrip(t *testing.T) {
	resetSiteCatalogForTest(t)

	record, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("load default general config: %v", err)
	}
	record.EPUBCSS = "body{font-family:serif;}"
	record.EPUBCSSFile = "./custom-epub.css"
	saved, err := SaveGeneralConfig(record)
	if err != nil {
		t.Fatalf("save general config: %v", err)
	}
	if saved.EPUBCSS != record.EPUBCSS || saved.EPUBCSSFile != record.EPUBCSSFile {
		t.Fatalf("saved config lost EPUB CSS fields: %+v", saved)
	}

	loaded, err := LoadGeneralConfig()
	if err != nil {
		t.Fatalf("reload general config: %v", err)
	}
	if loaded.EPUBCSS != record.EPUBCSS || loaded.EPUBCSSFile != record.EPUBCSSFile {
		t.Fatalf("reloaded config lost EPUB CSS fields: %+v", loaded)
	}

	cfg := DefaultConfig()
	if err := mergeGeneralConfig(&cfg); err != nil {
		t.Fatalf("merge general config: %v", err)
	}
	if cfg.General.Output.EPUBCSS != record.EPUBCSS || cfg.General.Output.EPUBCSSFile != record.EPUBCSSFile {
		t.Fatalf("runtime output config lost EPUB CSS fields: %+v", cfg.General.Output)
	}
}

func TestLoadWithReportStartupStages(t *testing.T) {
	resetSiteCatalogForTest(t)

	var stages []string
	cfg, path, err := LoadWithReport("", func(stage string) {
		stages = append(stages, stage)
	})
	if err != nil || cfg == nil || path == "" {
		t.Fatalf("load with report: cfg=%v path=%q err=%v", cfg != nil, path, err)
	}
	want := []string{
		"A1 · 创建默认配置",
		"A2 · 准备通用配置",
		"A3 · 解析数据库路径",
		"A4 · 检查数据库文件",
		"A5 · 创建数据库目录",
		"A6 · 创建 SQLite Dialector",
		"A7 · GORM 打开 SQLite 连接",
		"A8a · 迁移书源表",
		"A8b · 迁移配置表",
		"A8c · 迁移标签表",
		"A8d · 迁移书架表",
		"A9a · 写入默认书源",
		"A9b · 写入初始配置",
		"A9c · 更新旧版配置",
		"A10 · 查询通用配置",
		"A11 · 解析通用配置",
		"A12 · 读取书源配置",
		"A13 · 配置读取完成",
	}
	if !slices.Equal(stages, want) {
		t.Fatalf("startup stages: got %q, want %q", stages, want)
	}

	stages = nil
	if _, _, err := LoadWithReport("", func(stage string) {
		stages = append(stages, stage)
	}); err != nil {
		t.Fatalf("load existing config: %v", err)
	}
	want = []string{"A1 · 创建默认配置", "A2 · 准备通用配置", "A10 · 查询通用配置", "A11 · 解析通用配置", "A12 · 读取书源配置", "A13 · 配置读取完成"}
	if !slices.Equal(stages, want) {
		t.Fatalf("reload stages: got %q, want %q", stages, want)
	}
}
