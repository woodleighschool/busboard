package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"go.yaml.in/yaml/v4"
)

func Load(path string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The operator supplies the configuration path at startup.
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	cfg, err := Parse(data)
	if err != nil {
		return Config{}, fmt.Errorf("config %s: %w", path, err)
	}
	return cfg, nil
}

func Parse(data []byte) (Config, error) {
	cfg := Config{
		Title: "Bus services", BoardingLabel: "Boarding point",
		BusMinder: BusMinder{StaleAfter: 45 * time.Second},
		CollectionPoint: CollectionPoint{
			Latitude: math.NaN(), Longitude: math.NaN(), ArrivalRadiusM: 60, ApproachRadiusM: 1800,
		},
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, err
	}
	var extra any
	switch err := decoder.Decode(&extra); {
	case err == nil:
		return Config{}, errors.New("expected one YAML document")
	case !errors.Is(err, io.EOF):
		return Config{}, err
	}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
