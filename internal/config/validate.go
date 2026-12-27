package config

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var boardingColorPattern = regexp.MustCompile(`^#[[:xdigit:]]{6}$`)

func (c Config) validate() error {
	if strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.BoardingLabel) == "" {
		return errors.New("title and boarding_label must contain text")
	}
	group, err := uuid.Parse(c.BusMinder.Group)
	if err != nil || len(c.BusMinder.Group) != 36 || group == uuid.Nil {
		return errors.New("busminder.group must be a public BusMinder group UUID")
	}
	if c.BusMinder.StaleAfter <= 0 {
		return errors.New("busminder.stale_after must be positive")
	}
	point := c.CollectionPoint
	if !(point.Latitude >= -90 && point.Latitude <= 90 && point.Longitude >= -180 && point.Longitude <= 180) {
		return errors.New("collection_point requires a valid latitude and longitude")
	}
	if !(point.ApproachRadiusM > point.ArrivalRadiusM && point.ArrivalRadiusM > 0) ||
		math.IsInf(point.ApproachRadiusM, 1) {
		return errors.New("collection_point radii must be positive and finite, with approach_radius_m greater than arrival_radius_m")
	}
	if err := c.Window.validate(); err != nil {
		return err
	}
	if len(c.Services) == 0 {
		return errors.New("at least one service is required")
	}
	trips := make(map[int]bool, len(c.Services))
	for i, s := range c.Services {
		if strings.TrimSpace(s.Name) == "" || s.TripID <= 0 {
			return fmt.Errorf("service %d requires a name and a positive trip_id", i+1)
		}
		if trips[s.TripID] {
			return fmt.Errorf("duplicate trip_id %d", s.TripID)
		}
		trips[s.TripID] = true
		if s.DepartureStopID < 0 {
			return fmt.Errorf("service %d departure_stop_id must be positive when provided", i+1)
		}
		if s.BoardingColor != "" && (strings.TrimSpace(s.BoardingPoint) == "" || !boardingColorPattern.MatchString(s.BoardingColor)) {
			return fmt.Errorf("service %d boarding_color requires a boarding_point and a six-digit hex color", i+1)
		}
		if s.ScheduledDeparture != "" && !validTime(s.ScheduledDeparture) {
			return fmt.Errorf("service %d scheduled_departure must be HH:MM", i+1)
		}
	}
	return nil
}

func validTime(value string) bool {
	t, err := time.Parse("15:04", value)
	return err == nil && t.Format("15:04") == value
}

func validDate(value string) bool {
	_, err := time.Parse(time.DateOnly, value)
	return err == nil
}
