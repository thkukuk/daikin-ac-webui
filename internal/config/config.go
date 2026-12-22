// Package config loads daikin-ac-webui's YAML configuration file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"gopkg.in/yaml.v3"
)

// Device is one statically configured AC unit.
type Device struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
}

// TLS holds the server certificate/key file paths.
type TLS struct {
	Cert string `yaml:"cert"`
	Key  string `yaml:"key"`
}

// Auth holds the single shared login credential.
type Auth struct {
	Username     string `yaml:"username"`
	PasswordHash string `yaml:"passwordHash"`
}

// Discovery controls UDP discovery of devices not listed in Devices.
type Discovery struct {
	Enabled   bool   `yaml:"enabled"`
	Interface string `yaml:"interface,omitempty"`
}

// Config is daikin-ac-webui's full runtime configuration.
type Config struct {
	Listen              string    `yaml:"listen"`
	TLS                 TLS       `yaml:"tls"`
	Auth                Auth      `yaml:"auth"`
	Devices             []Device  `yaml:"devices,omitempty"`
	Discovery           Discovery `yaml:"discovery"`
	PollIntervalSeconds int       `yaml:"pollIntervalSeconds"`
}

func defaults() Config {
	return Config{
		Listen: ":8443",
		Discovery: Discovery{
			Enabled: true,
		},
		PollIntervalSeconds: 15,
	}
}

// Load reads cfgFile and overlays it on top of the defaults. A missing file
// is not an error, matching daikin-ac-ctrl's read_yaml_config behavior.
func Load(cfgFile string) (*Config, error) {
	cfg := defaults()

	data, err := os.ReadFile(cfgFile)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &cfg, nil
		}
		return nil, fmt.Errorf("reading %s: %w", cfgFile, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", cfgFile, err)
	}
	return &cfg, nil
}

// Validate checks that the configuration is complete enough to serve
// requests: TLS material and login credentials must be set.
func (c *Config) Validate() error {
	if c.TLS.Cert == "" || c.TLS.Key == "" {
		return errors.New("tls.cert and tls.key must be set")
	}
	if c.Auth.Username == "" || c.Auth.PasswordHash == "" {
		return errors.New("auth.username and auth.passwordHash must be set (see 'daikin-ac-webui genpasswd')")
	}
	if len(c.Devices) == 0 && !c.Discovery.Enabled {
		return errors.New("no devices configured and discovery is disabled")
	}
	return nil
}
