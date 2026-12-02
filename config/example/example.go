// Package example embeds yfin's shipped default configuration files and
// registers them with gosdk/cmd/config for `yfin config default`.
//
// Only CLI entrypoints (cmd/) should import this package so downstream library
// consumers (e.g. stock, data) keep their own app name and defaults.
package example

import (
	_ "embed"

	cfgcmd "github.com/bizshuk/gosdk/v2/cmd/config"
)

//go:embed settings.example.json
var Settings []byte

//go:embed .env.example
var Env []byte

func init() {
	cfgcmd.MustRegisterDefault("settings.json", Settings)
	cfgcmd.MustRegisterDefault(".env", Env)
}
