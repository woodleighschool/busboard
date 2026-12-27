package board

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/woodleighschool/busboard/internal/busminder"
	"github.com/woodleighschool/busboard/internal/config"
)

type Status string

const (
	Waiting     Status = "waiting"
	Approaching Status = "approaching"
	Arrived     Status = "arrived"
	Departed    Status = "departed"
	Unavailable Status = "unavailable"
)

type FeedStatus string

const (
	FeedPaused      FeedStatus = "paused"
	FeedLive        FeedStatus = "live"
	FeedUnavailable FeedStatus = "unavailable"
)

type Snapshot struct {
	Title         string     `json:"title"`
	Subtitle      string     `json:"subtitle,omitempty"`
	BoardingLabel string     `json:"boardingLabel"`
	Feed          FeedStatus `json:"feed" enum:"paused,live,unavailable"`
	Services      []Service  `json:"services" nullable:"false"`
}

type Service struct {
	Name               string     `json:"name"`
	Route              string     `json:"route,omitempty"`
	Qualifier          string     `json:"qualifier,omitempty"`
	BoardingPoint      string     `json:"boardingPoint,omitempty"`
	BoardingColor      string     `json:"boardingColor,omitempty"`
	ScheduledDeparture *time.Time `json:"scheduledDeparture,omitempty"`
	Status             Status     `json:"status" enum:"waiting,approaching,arrived,departed,unavailable"`
}

type Board struct {
	cfg      config.Config
	location *time.Location

	mu      sync.Mutex
	changed chan struct{}
	date    time.Time
	healthy bool
	trips   map[int]trip
}

type trip struct {
	departureStopID int
	buses           map[int]observation
}

type observation struct {
	at                time.Time
	endedAt           time.Time
	distance          float64
	status            Status
	arrived           bool
	dwellStart        busminder.Position
	referenceDistance float64
}

func (o *observation) running() bool {
	return o.at.After(o.endedAt)
}

func (o *observation) fresh(now time.Time, ttl time.Duration) bool {
	return o.running() && now.Before(o.at.Add(ttl))
}

func New(cfg config.Config, location *time.Location) *Board {
	return &Board{cfg: cfg, location: location, changed: make(chan struct{})}
}

// Watch returns the board and the signals that can invalidate it.
func (b *Board) Watch(now time.Time) (Snapshot, time.Time, <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()

	date, next, collecting := b.cfg.Window.Interval(now.In(b.location))
	feed := FeedLive
	switch {
	case !collecting:
		feed = FeedPaused
		// Overnight windows roll the service date forward at closing.
		// Keep the outgoing timetable with its last fresh observations.
		if !date.Equal(b.date) && b.hasFreshPositions(now) {
			date = b.date
		}
	case !b.healthy || b.cfg.Window.Restricted() && !date.Equal(b.date):
		feed = FeedUnavailable
	}
	snapshot := Snapshot{
		Title: b.cfg.Title, Subtitle: b.cfg.Subtitle, BoardingLabel: b.cfg.BoardingLabel,
		Feed: feed, Services: make([]Service, 0, len(b.cfg.Services)),
	}
	var trips map[int]trip
	if date.Equal(b.date) {
		trips = b.trips
	}
	for _, service := range b.cfg.Services {
		var status Status
		status, next = b.serviceStatus(now, next, trips[service.TripID].buses, feed)
		snapshot.Services = append(snapshot.Services, Service{
			Name: service.Name, Route: service.Route, Qualifier: service.Qualifier,
			BoardingPoint: service.BoardingPoint, BoardingColor: service.BoardingColor,
			ScheduledDeparture: b.cfg.Window.Departure(date, service.ScheduledDeparture), Status: status,
		})
	}
	return snapshot, next, b.changed
}

func (b *Board) hasFreshPositions(now time.Time) bool {
	for _, service := range b.trips {
		for _, bus := range service.buses {
			if bus.fresh(now, b.cfg.BusMinder.StaleAfter) {
				return true
			}
		}
	}
	return false
}

func (b *Board) serviceStatus(now, next time.Time, buses map[int]observation, feed FeedStatus) (Status, time.Time) {
	var fresh int
	var current, latest observation
	for _, bus := range buses {
		if bus.at.After(latest.at) || (bus.at.Equal(latest.at) && bus.status != Departed) {
			latest = bus
		}
		if bus.fresh(now, b.cfg.BusMinder.StaleAfter) {
			fresh++
			current = bus
			if expires := bus.at.Add(b.cfg.BusMinder.StaleAfter); expires.Before(next) {
				next = expires
			}
		}
	}
	switch {
	case fresh == 1 && current.status == Departed, fresh == 0 && latest.status == Departed:
		return Departed, next
	case feed != FeedUnavailable && len(buses) == 0:
		return Waiting, next
	case !b.healthy || fresh != 1:
		return Unavailable, next
	default:
		return current.status, next
	}
}

func (b *Board) Run(ctx context.Context, logger *slog.Logger, feed busminder.Feed) {
	baseDelay := time.Second
	retryDelay := baseDelay
	restricted := b.cfg.Window.Restricted()
	for ctx.Err() == nil {
		now := time.Now().In(b.location)
		_, boundary, active := b.cfg.Window.Interval(now)
		if !active {
			retryDelay = baseDelay
			if !wait(ctx, time.Until(boundary)) {
				return
			}
			continue
		}
		session, cancel := ctx, func() {}
		if restricted {
			session, cancel = context.WithDeadline(ctx, boundary)
		}
		err := feed.Run(session, func(updates []busminder.Update) {
			retryDelay = baseDelay
			b.receive(time.Now(), updates)
		})
		paused := errors.Is(session.Err(), context.DeadlineExceeded)
		cancel()
		if ctx.Err() != nil {
			return
		}
		// A scheduled stop preserves the last known feed health until
		// the next window. Watch already wakes at the boundary.
		if paused {
			continue
		}
		b.mu.Lock()
		b.healthy = false
		b.notify()
		b.mu.Unlock()

		logger.WarnContext(ctx, "BusMinder connection lost", "error", err, "retry_in", retryDelay)
		if !wait(ctx, retryDelay) {
			return
		}
		retryDelay = min(retryDelay*2, 30*time.Second)
	}
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (b *Board) receive(now time.Time, updates []busminder.Update) {
	b.mu.Lock()
	defer b.mu.Unlock()

	date, _, active := b.cfg.Window.Interval(now.In(b.location))
	if !active {
		return
	}
	changed := !b.healthy || !date.Equal(b.date)
	if !date.Equal(b.date) {
		b.date = date
		b.trips = make(map[int]trip, len(b.cfg.Services))
		for _, service := range b.cfg.Services {
			b.trips[service.TripID] = trip{departureStopID: service.DepartureStopID, buses: make(map[int]observation)}
		}
	}
	b.healthy = true
	for _, update := range updates {
		if update.GPS != nil {
			changed = b.position(now, *update.GPS) || changed
		}
		if end := update.End; end != nil {
			buses := b.trips[end.TripID].buses
			if buses == nil {
				continue
			}
			// End has no timestamp and can arrive before the first GPS fix.
			// Keep the cutoff even when there is no position to retire.
			last := buses[end.BusID]
			last.endedAt = now
			if last.at.After(now) {
				last.endedAt = last.at
			}
			buses[end.BusID] = last
			changed = true
		}
	}
	if changed {
		b.notify()
	}
}

func (b *Board) position(now time.Time, gps busminder.Position) bool {
	service, ok := b.trips[gps.TripID]
	if !ok {
		return false
	}
	at := gps.ObservedAt
	date, _, _ := b.cfg.Window.Interval(at.In(b.location))
	if !date.Equal(b.date) ||
		at.After(now.Add(5*time.Second)) || !now.Before(at.Add(b.cfg.BusMinder.StaleAfter)) {
		return false
	}
	last := service.buses[gps.BusID]
	if !at.After(last.at) || !at.After(last.endedAt) {
		return false
	}
	if !last.running() {
		last = observation{endedAt: last.endedAt}
	}
	service.buses[gps.BusID] = b.track(now, gps, last, service.departureStopID)
	return true
}

func (b *Board) track(now time.Time, gps busminder.Position, last observation, stopID int) observation {
	point := b.cfg.CollectionPoint
	distance := distanceMetres(point.Latitude, point.Longitude, gps.Latitude, gps.Longitude)
	exit := point.ArrivalRadiusM * 1.5
	current := observation{
		at: gps.ObservedAt, endedAt: last.endedAt, distance: distance, referenceDistance: distance,
		status: Waiting, arrived: last.arrived,
	}
	recent := last.fresh(now, b.cfg.BusMinder.StaleAfter)
	switch {
	case last.status == Departed, distance > exit && b.leftStop(gps, stopID, last.endedAt),
		recent && last.arrived && last.distance > exit && distance > exit:
		current.status = Departed
	case recent && last.status == Arrived && distance <= exit:
		current.status = Arrived
	case distance <= point.ArrivalRadiusM && current.trackDwell(gps, last.dwellStart, recent):
		current.status = Arrived
		current.arrived = true
	case last.arrived:
		current.status = Unavailable
	case recent && distance <= point.ApproachRadiusM:
		current.trackApproach(last)
	}
	return current
}

func (b *Board) leftStop(gps busminder.Position, stopID int, endedAt time.Time) bool {
	if stopID == 0 || gps.LastStopID != stopID || !gps.LastDepartureAt.After(endedAt) || gps.LastDepartureAt.After(gps.ObservedAt) {
		return false
	}
	date, _, _ := b.cfg.Window.Interval(gps.LastDepartureAt.In(b.location))
	return date.Equal(b.date)
}

func (o *observation) trackDwell(gps, start busminder.Position, recent bool) bool {
	const (
		driftMetres = 10
		minDwell    = 5 * time.Second
	)
	// Measure displacement from a fixed point so frequent reports from a
	// moving bus cannot accumulate dwell time as it crosses the area.
	if !recent || start.ObservedAt.IsZero() ||
		distanceMetres(start.Latitude, start.Longitude, gps.Latitude, gps.Longitude) > driftMetres {
		o.dwellStart = gps
		return false
	}
	o.dwellStart = start
	return gps.ObservedAt.Sub(start.ObservedAt) >= minDwell
}

func (o *observation) trackApproach(last observation) {
	// Compare with the closest fix while approaching and the furthest
	// while waiting so small movements add up despite GPS drift.
	const margin = 15
	switch {
	case last.status == Approaching:
		if o.distance < last.referenceDistance+margin {
			o.referenceDistance = min(last.referenceDistance, o.distance)
			o.status = Approaching
		}
	case o.distance+margin < last.referenceDistance:
		o.status = Approaching
	default:
		o.referenceDistance = max(last.referenceDistance, o.distance)
	}
}

func (b *Board) notify() {
	close(b.changed)
	b.changed = make(chan struct{})
}

func distanceMetres(lat1, lng1, lat2, lng2 float64) float64 {
	const radians = math.Pi / 180
	sinLat := math.Sin((lat2 - lat1) * radians / 2)
	sinLng := math.Sin((lng2 - lng1) * radians / 2)
	a := sinLat*sinLat + math.Cos(lat1*radians)*math.Cos(lat2*radians)*sinLng*sinLng
	return 2 * 6371000 * math.Asin(math.Sqrt(min(a, 1)))
}
