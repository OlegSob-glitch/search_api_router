package config

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Database DatabaseConfig `yaml:"database"`
	Cache    CacheConfig    `yaml:"cache"`
	Metrics  MetricsConfig  `yaml:"metrics"`
	Services ServicesConfig `yaml:"services"`
}

type ServerConfig struct {
	Host      string `yaml:"host"`
	Port      int    `yaml:"port"`
	MaxThreads int   `yaml:"max_threads"`
	QueueSize int    `yaml:"queue_size"`
}

type DatabaseConfig struct {
	Path string `yaml:"path"`
}

type CacheConfig struct {
	RetentionMonths int `yaml:"retention_months"`
	KeywordCount    int `yaml:"keyword_count"`
}

type MetricsConfig struct {
	RetentionDays int `yaml:"retention_days"`
}

type ServicesConfig struct {
	Tavily    ServiceConfig `yaml:"tavily"`
	Exa       ServiceConfig `yaml:"exa"`
	Brave     ServiceConfig `yaml:"brave"`
	Context7  ServiceConfig `yaml:"context7"`
}

type ServiceConfig struct {
	DefaultLimit int    `yaml:"default_limit"`
	APIBase      string `yaml:"api_base"`
}

// Load reads and parses the configuration file
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return &config, nil
}

// DefaultConfig returns a configuration with default values
func DefaultConfig() *Config {
	return &Config{
		Server: ServerConfig{
			Host:      "0.0.0.0",
			Port:      8080,
			MaxThreads: 20,
			QueueSize:  100,
		},
		Database: DatabaseConfig{
			Path: "./data/search_router.db",
		},
		Cache: CacheConfig{
			RetentionMonths: 3,
			KeywordCount:    3,
		},
		Metrics: MetricsConfig{
			RetentionDays: 15,
		},
		Services: ServicesConfig{
			Tavily: ServiceConfig{
				DefaultLimit: 1000,
				APIBase:      "https://api.tavily.com",
			},
			Exa: ServiceConfig{
				DefaultLimit: 1000,
				APIBase:      "https://api.exa.ai",
			},
			Brave: ServiceConfig{
				DefaultLimit: 1000,
				APIBase:      "https://api.search.brave.com",
			},
			Context7: ServiceConfig{
				DefaultLimit: 1000,
				APIBase:      "https://context7.com",
			},
		},
	}
}
