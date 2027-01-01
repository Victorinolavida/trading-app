// Package config holds the configuration of the modular monolith.
package config

import (
	usersconfig "github.com/victorinolavida/auth/config"
	gatewayconfig "github.com/victorinolavida/gateway/config"
	pkgconfig "github.com/victorinolavida/pkg/config"
)

// Config is the single configuration file of the monolith.
type Config struct {
	Env                   string                    `koanf:"env"`
	Server                gatewayconfig.Server      `koanf:"server"`
	Database              pkgconfig.Database        `koanf:"database"`
	Token                 pkgconfig.TokenConfig     `koanf:"token"`
	Cookie                pkgconfig.CookieConfig    `koanf:"cookie"`
	AllowInternalCrossing bool                      `koanf:"allow_internal_crossing"`
	PasswordReset         usersconfig.PasswordReset `koanf:"password_reset"`
}

// DatabaseFor returns the connection settings for a module's own schema.
func (c Config) DatabaseFor(schema string) pkgconfig.Database {
	database := c.Database
	database.Schema = schema
	return database
}

// Gateway returns the settings the HTTP layer needs.
func (c Config) Gateway() gatewayconfig.Config {
	return gatewayconfig.Config{
		Env:    c.Env,
		Server: c.Server,
		Token:  c.Token,
		Cookie: c.Cookie,
	}
}

// Validate reports settings the monolith cannot safely run with.
func (c Config) Validate() error {
	return c.Gateway().Validate()
}
