package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

const (
	configDir  = ".hibob-cli"
	configFile = "config"
	configType = "yaml"
)

type Config struct {
	ServiceUserID string `mapstructure:"service_user_id"`
	Token         string `mapstructure:"token"`
	BaseURL       string `mapstructure:"base_url"`
	OutputFormat  string `mapstructure:"output_format"`
}

func configPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, configDir)
}

func Init() {
	dir := configPath()
	viper.SetConfigName(configFile)
	viper.SetConfigType(configType)
	viper.AddConfigPath(dir)

	viper.SetDefault("base_url", "https://api.hibob.com/v1")
	viper.SetDefault("output_format", "json")

	viper.SetEnvPrefix("HIBOB")
	viper.AutomaticEnv()

	_ = viper.ReadInConfig()
}

func Load() (*Config, error) {
	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	return &cfg, nil
}

func Save(cfg *Config) error {
	dir := configPath()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("creating config dir: %w", err)
	}

	viper.Set("service_user_id", cfg.ServiceUserID)
	viper.Set("token", cfg.Token)
	viper.Set("base_url", cfg.BaseURL)
	viper.Set("output_format", cfg.OutputFormat)

	path := filepath.Join(dir, configFile+"."+configType)
	return viper.WriteConfigAs(path)
}

func Validate() error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	if cfg.ServiceUserID == "" || cfg.Token == "" {
		return fmt.Errorf(
			"credentials not configured, run: hibob auth login",
		)
	}
	return nil
}
