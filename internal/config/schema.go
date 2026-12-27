package config

import "time"

type Config struct {
	Title           string          `yaml:"title"`
	Subtitle        string          `yaml:"subtitle"`
	BoardingLabel   string          `yaml:"boarding_label"`
	BusMinder       BusMinder       `yaml:"busminder"`
	CollectionPoint CollectionPoint `yaml:"collection_point"`
	Window          Window          `yaml:"service_window"`
	Services        []Service       `yaml:"services"`
}

type BusMinder struct {
	Group      string        `yaml:"group"`
	StaleAfter time.Duration `yaml:"stale_after"`
}

type CollectionPoint struct {
	Latitude        float64 `yaml:"latitude"`
	Longitude       float64 `yaml:"longitude"`
	ArrivalRadiusM  float64 `yaml:"arrival_radius_m"`
	ApproachRadiusM float64 `yaml:"approach_radius_m"`
}

type Window struct {
	Opens         string      `yaml:"opens"`
	Closes        string      `yaml:"closes"`
	Days          []string    `yaml:"days"`
	DateRanges    []DateRange `yaml:"date_ranges"`
	ExcludedDates []string    `yaml:"excluded_dates"`
}

type DateRange struct {
	From    string `yaml:"from"`
	Through string `yaml:"through"`
}

type Service struct {
	Name               string `yaml:"name"`
	Route              string `yaml:"route"`
	Qualifier          string `yaml:"qualifier"`
	BoardingPoint      string `yaml:"boarding_point"`
	BoardingColor      string `yaml:"boarding_color"`
	ScheduledDeparture string `yaml:"scheduled_departure"`
	TripID             int    `yaml:"trip_id"`
	DepartureStopID    int    `yaml:"departure_stop_id"`
}
