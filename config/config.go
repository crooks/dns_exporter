package config

import (
	"flag"
	"fmt"
	"io"
	"net"
	"os"

	"gopkg.in/yaml.v3"
)

const (
	defaultAddress  = "0.0.0.0"
	defaultPort     = 9117
	defaultNS       = "8.8.8.8:53"
	defaultLogLevel = "info"
	defaultDNSPort  = "53"
	defaultCfgFile  = "config.yml"
)

// Flags are the command line Flags
type Flags struct {
	Config string
	Debug  bool
}

// ResolveItem lists the nameservers that a domain should be looked up at.
type ResolveItem struct {
	Nameservers []string `yaml:"nameservers"`
}

// Config contains the dns_exporter configuration data
type Config struct {
	Logging struct {
		LevelStr string `yaml:"level"`
	} `yaml:"logging"`
	Exporter struct {
		Address string `yaml:"address"`
		Port    int    `yaml:"port"`
	} `yaml:"exporter"`
	DefaultNS string                 `yaml:"default_ns"`
	Resolve   map[string]ResolveItem `yaml:"resolve"`
}

// ListenAddress returns the host:port the HTTP exporter should listen on.
func (c *Config) ListenAddress() string {
	return net.JoinHostPort(c.Exporter.Address, fmt.Sprint(c.Exporter.Port))
}

// addDNSPort appends the default DNS port to a nameserver address that
// doesn't already specify one.  Both IPv4 and IPv6 addresses are handled.
func addDNSPort(hostname string) string {
	if _, _, err := net.SplitHostPort(hostname); err == nil {
		return hostname
	}
	// Strip brackets from an IPv6 address given without a port, e.g. "[::1]".
	if len(hostname) > 1 && hostname[0] == '[' && hostname[len(hostname)-1] == ']' {
		hostname = hostname[1 : len(hostname)-1]
	}
	return net.JoinHostPort(hostname, defaultDNSPort)
}

// ParseConfig imports a yaml formatted config file into a Config struct
func ParseConfig(filename string) (*Config, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return Parse(file)
}

// Parse decodes a yaml formatted config from r and applies defaults.
func Parse(r io.Reader) (*Config, error) {
	cfg := &Config{}
	if err := yaml.NewDecoder(r).Decode(cfg); err != nil && err != io.EOF {
		return nil, err
	}
	cfg.applyDefaults()
	return cfg, nil
}

// applyDefaults fills in unset options and normalises nameserver addresses.
func (c *Config) applyDefaults() {
	if c.Exporter.Address == "" {
		c.Exporter.Address = defaultAddress
	}
	if c.Exporter.Port == 0 {
		c.Exporter.Port = defaultPort
	}
	if c.Logging.LevelStr == "" {
		c.Logging.LevelStr = defaultLogLevel
	}
	if c.DefaultNS == "" {
		c.DefaultNS = defaultNS
	}
	c.DefaultNS = addDNSPort(c.DefaultNS)
	// TODO: Validate IP address syntax
	for domain, item := range c.Resolve {
		if len(item.Nameservers) == 0 {
			// Domains without explicit nameservers are looked up at the default.
			item.Nameservers = []string{c.DefaultNS}
		}
		for n := range item.Nameservers {
			item.Nameservers[n] = addDNSPort(item.Nameservers[n])
		}
		c.Resolve[domain] = item
	}
}

// ParseFlags processes command line arguments (excluding the program name)
// in the standard format: --foo=bar
func ParseFlags(args []string) (*Flags, error) {
	f := new(Flags)
	fs := flag.NewFlagSet("dns_exporter", flag.ContinueOnError)
	fs.StringVar(&f.Config, "config", defaultCfgFile, "Path to dns_exporter configuration file")
	fs.BoolVar(&f.Debug, "debug", false, "Expand logging with Debug level messaging and format")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return f, nil
}
