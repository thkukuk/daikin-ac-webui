// Package config loads daikin-ac-webui's YAML configuration file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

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
	BasePath            string    `yaml:"basePath,omitempty"`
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
	bp, err := NormalizeBasePath(c.BasePath)
	if err != nil {
		return err
	}
	c.BasePath = bp
	return nil
}

// NormalizeBasePath turns a user supplied URL path prefix (e.g. "daikin",
// "/daikin" or "/daikin/") into the canonical form "/daikin" used to build
// URLs. The root path ("", "/") normalizes to "".
func NormalizeBasePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if strings.ContainsAny(p, "?#%\\\"'<> \t\r\n") || strings.Contains(p, "//") || strings.Contains(p, "..") {
		return "", fmt.Errorf("invalid basePath %q", p)
	}
	p = strings.Trim(p, "/")
	if p == "" {
		return "", nil
	}
	return "/" + p, nil
}
