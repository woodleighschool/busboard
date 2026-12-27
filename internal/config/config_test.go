package config

import (
	"bytes"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

const exampleGroup = "f98478c3-5605-4407-9136-71818b4cc737"

func TestExampleConfig(t *testing.T) {
	data, err := os.ReadFile("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err == nil {
		t.Fatal("accepted the placeholder BusMinder group")
	}
	data = bytes.Replace(data, []byte(uuid.Nil.String()), []byte(exampleGroup), 1)
	if _, err := Parse(data); err != nil {
		t.Fatalf("example with a configured group: %v", err)
	}
}

func TestStrictConfig(t *testing.T) {
	const feed = "busminder: {group: " + exampleGroup + "}\n"
	const point = "collection_point: {latitude: 0, longitude: 0}\n"
	const service = "services:\n  - {name: Riverside, trip_id: 101}\n"
	cfg, err := Parse([]byte(feed + point + service))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Title != "Bus services" || cfg.BoardingLabel != "Boarding point" ||
		cfg.Window.Opens != "" || cfg.Services[0].ScheduledDeparture != "" ||
		cfg.Services[0].BoardingPoint != "" || cfg.Services[0].DepartureStopID != 0 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	for description, invalid := range map[string]string{
		"unknown key":     feed + point + service + "other: true\n",
		"second document": feed + point + service + "---\ntitle: Other\n",
		"duplicate trip":  feed + point + service + "  - {name: Park, trip_id: 101}\n",
		"missing point":   feed + service,
		"partial point":   feed + "collection_point: {latitude: 0}\n" + service,
		"missing trip":    feed + point + "services:\n  - {name: Riverside}\n",
		"invalid color":   feed + point + "services:\n  - {name: Riverside, trip_id: 101, boarding_point: A, boarding_color: '#gg1234'}\n",
		"color alone":     feed + point + "services:\n  - {name: Riverside, trip_id: 101, boarding_color: '#123456'}\n",
	} {
		t.Run(description, func(t *testing.T) {
			if _, err := Parse([]byte(invalid)); err == nil {
				t.Fatal("accepted invalid config")
			}
		})
	}
}

func TestOvernightOperatingInterval(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	w := Window{
		Opens: "19:00", Closes: "00:30", Days: []string{"sat"},
		ExcludedDates: []string{"2026-01-10"},
	}
	for _, tt := range []struct {
		at, day, boundary string
		active            bool
	}{
		{"2026-01-03 18:59", "2026-01-03", "2026-01-03 19:00", false},
		{"2026-01-03 19:00", "2026-01-03", "2026-01-04 00:30", true},
		{"2026-01-04 00:15", "2026-01-03", "2026-01-04 00:30", true},
		{"2026-01-04 00:30", "2026-01-04", "2026-01-04 19:00", false},
		{"2026-01-11 00:15", "2026-01-10", "2026-01-11 00:30", false},
	} {
		t.Run(tt.at, func(t *testing.T) {
			const layout = "2006-01-02 15:04"
			now, err := time.ParseInLocation(layout, tt.at, zone)
			if err != nil {
				t.Fatal(err)
			}
			date, boundary, active := w.Interval(now)
			if day := date.Format(time.DateOnly); day != tt.day || boundary.Format(layout) != tt.boundary || active != tt.active {
				t.Fatalf("interval = %q %s %t, want %q %s %t", day, boundary, active, tt.day, tt.boundary, tt.active)
			}
		})
	}
}
