package config

import (
	"fmt"
	"os"
	"path/filepath"
)

func Load(explicitPath string) (*Config, string, error) {
	return LoadWithReport(explicitPath, nil)
}

// LoadWithReport reports the next configuration operation before running it.
func LoadWithReport(explicitPath string, report func(string)) (*Config, string, error) {
	if report == nil {
		report = func(string) {}
	}
	_ = explicitPath
	report("A1 · 创建默认配置")
	cfg := DefaultConfig()
	if err := mergeGeneralConfigWithReport(&cfg, report); err != nil {
		return nil, "", fmt.Errorf("load db general config: %w", err)
	}
	report("A12 · 读取书源配置")
	if err := mergeSiteCatalog(&cfg); err != nil {
		return nil, "", fmt.Errorf("load db site catalog: %w", err)
	}
	report("A13 · 配置读取完成")
	return &cfg, SiteCatalogPath(), nil
}

func FindConfigPath(explicitPath string) (string, error) {
	if explicitPath != "" {
		if _, err := os.Stat(explicitPath); err != nil {
			return "", err
		}
		return explicitPath, nil
	}

	path := filepath.Clean(DefaultConfigFilename)
	if _, err := os.Stat(path); err != nil {
		return "", err
	}

	return path, nil
}
