package config

import (
	"fmt"

	"github.com/caarlos0/env/v11"
)

// Runtime holds the server settings and the configured board.
type Runtime struct {
	Config string `env:"CONFIG,notEmpty" envDefault:"config.yaml"`
	Listen string `env:"LISTEN,notEmpty" envDefault:":8080"`
	Board  Config `env:"-"`
}

// LoadRuntime reads BUSBOARD_* settings and the selected YAML file.
func LoadRuntime() (Runtime, error) {
	var cfg Runtime
	if err := env.ParseWithOptions(&cfg, env.Options{Prefix: "BUSBOARD_"}); err != nil {
		return Runtime{}, fmt.Errorf("read environment: %w", err)
	}
	board, err := Load(cfg.Config)
	if err != nil {
		return Runtime{}, err
	}
	cfg.Board = board
	return cfg, nil
}
