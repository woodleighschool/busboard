package board

import (
	"testing"
	"time"

	"github.com/woodleighschool/busboard/internal/busminder"
	"github.com/woodleighschool/busboard/internal/config"
)

func TestProgressDoesNotDependOnTheTimetableOrStopOrder(t *testing.T) {
	for _, clock := range []string{"", "15:55", "15:20"} {
		t.Run("scheduled departure "+clock, func(t *testing.T) {
			b, start := newTestBoard(t)
			b.cfg.Services[0].ScheduledDeparture = clock
			checkStatus(t, b, start, Unavailable)
			b.receive(start, nil)
			checkStatus(t, b, start, Waiting)

			other := busminder.Vehicle{TripID: 102, BusID: 201}
			b.receive(start, []busminder.Update{{GPS: &busminder.Position{
				Vehicle:    other,
				ObservedAt: start, Latitude: 48.84998, Longitude: 2.35,
			}}})
			checkStatus(t, b, start, Waiting)

			// The vehicle last visited another stop before approaching this one.
			checkStatus(t, b, report(b, start, 201, 48.84000, 301, start), Waiting)
			checkStatus(t, b, report(b, start.Add(10*time.Second), 201, 48.84500, 301, start), Approaching)
			checkStatus(t, b, report(b, start.Add(20*time.Second), 201, 48.84990, 301, start), Approaching)
			checkStatus(t, b, report(b, start.Add(30*time.Second), 201, 48.84998, 301, start), Arrived)
			checkStatus(t, b, report(b, start.Add(40*time.Second), 201, 48.84930, 301, start), Arrived)
			checkStatus(t, b, report(b, start.Add(50*time.Second), 201, 48.84500, 301, start), Unavailable)
			checkStatus(t, b, report(b, start.Add(60*time.Second), 201, 48.84000, 301, start), Departed)

			row := snapshotAt(b, start.Add(time.Minute)).Services[0]
			if clock == "" && row.ScheduledDeparture != nil ||
				clock != "" && (row.ScheduledDeparture == nil || row.ScheduledDeparture.Format("15:04") != clock) {
				t.Fatalf("timetable value = %v, want %q", row.ScheduledDeparture, clock)
			}
		})
	}
}

func TestArrivalRequiresStayingAtTheCollectionPoint(t *testing.T) {
	for _, cadence := range []time.Duration{time.Second, 10 * time.Second} {
		t.Run(cadence.String(), func(t *testing.T) {
			b, start := newTestBoard(t)
			// A 30 km/h pass. The fixes at 10s and 20s are equally far
			// from the centre, on opposite sides of the collection point.
			for elapsed := time.Duration(0); elapsed <= 30*time.Second; elapsed += cadence {
				lat := 48.848875 + elapsed.Seconds()*0.000075
				now := report(b, start.Add(elapsed), 201, lat, 0, time.Time{})
				if got := snapshotAt(b, now).Services[0].Status; got == Arrived || got == Departed {
					t.Fatalf("passing vehicle at %s: %s", elapsed, got)
				}
			}
		})
	}

	b, start := newTestBoard(t)
	for i := range 11 {
		// Frequent fixes with a few metres of GPS drift while parked.
		now := report(b, start.Add(time.Duration(i)*time.Second), 201, 48.84997+float64(i%2)*0.00004, 0, time.Time{})
		if i == 1 {
			checkStatus(t, b, now, Waiting)
		}
	}
	checkStatus(t, b, start.Add(10*time.Second), Arrived)
}

func TestApproachTracksCumulativeMovement(t *testing.T) {
	b, start := newTestBoard(t)
	report(b, start, 201, 48.84600, 0, time.Time{})
	checkStatus(t, b, report(b, start.Add(10*time.Second), 201, 48.84700, 0, time.Time{}), Approaching)
	// Each step is small enough to look like GPS noise on its own.
	for i, lat := range []float64{48.84692, 48.84684, 48.84676, 48.84668} {
		report(b, start.Add(time.Duration(20+i*10)*time.Second), 201, lat, 0, time.Time{})
	}
	checkStatus(t, b, start.Add(50*time.Second), Waiting)
	for i, lat := range []float64{48.84676, 48.84684, 48.84692} {
		report(b, start.Add(time.Duration(60+i*10)*time.Second), 201, lat, 0, time.Time{})
	}
	checkStatus(t, b, start.Add(80*time.Second), Approaching)
}

func TestTripEndBeforeFirstPosition(t *testing.T) {
	b, end := newTestBoard(t)
	b.cfg.Services[0].DepartureStopID = 302
	vehicle := busminder.Vehicle{TripID: 101, BusID: 201}
	b.receive(end, []busminder.Update{{End: &vehicle}})

	late := end.Add(time.Second)
	for _, age := range []time.Duration{15 * time.Second, 5 * time.Second} {
		b.receive(late, []busminder.Update{{GPS: &busminder.Position{
			Vehicle: vehicle, ObservedAt: end.Add(-age), Latitude: 48.84998, Longitude: 2.35,
		}}})
	}
	checkStatus(t, b, late, Unavailable)

	restart := end.Add(30 * time.Minute)
	oldDeparture := end.Add(-time.Minute)
	checkStatus(t, b, report(b, restart, 201, 48.84000, 302, oldDeparture), Waiting)
	report(b, restart.Add(10*time.Second), 201, 48.84998, 302, oldDeparture)
	checkStatus(t, b, report(b, restart.Add(20*time.Second), 201, 48.84998, 302, oldDeparture), Arrived)
}

func TestTripEndAloneDoesNotSignalDeparture(t *testing.T) {
	b, start := newTestBoard(t)
	report(b, start, 201, 48.84998, 0, time.Time{})
	now := report(b, start.Add(10*time.Second), 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, now, Arrived)
	end := busminder.Vehicle{TripID: 101, BusID: 201}
	b.receive(now.Add(time.Second), []busminder.Update{{End: &end}})
	checkStatus(t, b, now.Add(time.Second), Unavailable)
}

func TestLateExitDoesNotRestoreAnExpiredArrival(t *testing.T) {
	b, start := newTestBoard(t)
	report(b, start, 201, 48.84998, 0, time.Time{})
	arrival := report(b, start.Add(10*time.Second), 201, 48.84998, 0, time.Time{})
	expiry := arrival.Add(b.cfg.BusMinder.StaleAfter)
	checkStatus(t, b, expiry, Unavailable)

	late := expiry.Add(time.Second)
	b.receive(late, []busminder.Update{{GPS: &busminder.Position{
		TripID: 101, BusID: 201, ObservedAt: expiry.Add(-time.Second),
		Latitude: 48.84500, Longitude: 2.35,
	}}})
	checkStatus(t, b, late, Unavailable)
	checkStatus(t, b, report(b, late.Add(10*time.Second), 201, 48.84000, 0, time.Time{}), Departed)
}

func TestDepartureCanBeEstablishedFromTheConfiguredStop(t *testing.T) {
	b, start := newTestBoard(t)
	b.cfg.Services[0].DepartureStopID = 302
	checkStatus(t, b, report(b, start, 201, 48.84500, 301, start), Waiting)
	checkStatus(t, b, report(b, start.Add(10*time.Second), 201, 48.84490, 302, start.AddDate(0, 0, -1)), Waiting)
	checkStatus(t, b, report(b, start.Add(20*time.Second), 201, 48.84998, 302, start), Approaching)
	now := report(b, start.Add(30*time.Second), 201, 48.84000, 302, start)
	checkStatus(t, b, now, Departed)
	b.healthy = false
	snapshot := snapshotAt(b, now.Add(time.Minute))
	if snapshot.Feed != FeedUnavailable || snapshot.Services[0].Status != Departed {
		t.Fatalf("disconnect lost confirmed departure: %+v", snapshot)
	}

	end := busminder.Vehicle{TripID: 101, BusID: 201}
	ended := now.Add(2 * time.Minute)
	b.receive(ended, []busminder.Update{{End: &end}})
	checkStatus(t, b, ended, Departed)
	previous := ended.Add(-5 * time.Second)
	b.receive(ended.Add(time.Second), []busminder.Update{{GPS: &busminder.Position{
		Vehicle: end, ObservedAt: previous, Latitude: 48.84998, Longitude: 2.35,
	}}})
	checkStatus(t, b, ended.Add(time.Second), Departed)
	restart := ended.Add(30 * time.Minute)
	checkStatus(t, b, report(b, restart, 201, 48.84000, 302, previous), Waiting)
	checkStatus(t, b, report(b, restart.Add(10*time.Second), 201, 48.84500, 302, previous), Approaching)
	checkStatus(t, b, report(b, restart.Add(20*time.Second), 201, 48.84000, 302, restart.Add(15*time.Second)), Departed)
}

func TestLostProgressRequiresFreshEvidence(t *testing.T) {
	b, start := newTestBoard(t)
	report(b, start, 201, 48.84000, 0, time.Time{})
	approach := report(b, start.Add(10*time.Second), 201, 48.84500, 0, time.Time{})
	checkStatus(t, b, approach, Approaching)
	expiry := approach.Add(b.cfg.BusMinder.StaleAfter)
	b.receive(expiry, nil)
	checkStatus(t, b, expiry, Unavailable)

	report(b, expiry.Add(time.Second), 201, 48.84998, 0, time.Time{})
	arrival := report(b, expiry.Add(10*time.Second), 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, arrival, Arrived)
	expiry = arrival.Add(b.cfg.BusMinder.StaleAfter)
	checkStatus(t, b, expiry, Unavailable)
	// This fix is inside the wider exit radius, but the arrival has expired.
	checkStatus(t, b, report(b, expiry, 201, 48.84930, 0, time.Time{}), Unavailable)
	checkStatus(t, b, report(b, expiry.Add(time.Second), 201, 48.84998, 0, time.Time{}), Unavailable)
	checkStatus(t, b, report(b, expiry.Add(10*time.Second), 201, 48.84998, 0, time.Time{}), Arrived)
}

func TestArrivalIsSpecificToOneServiceAndRequiresAWorkingFeed(t *testing.T) {
	b, start := newTestBoard(t)
	b.cfg.Services = append(b.cfg.Services, config.Service{TripID: 102, Name: "Riverside"})
	report(b, start, 201, 48.84998, 0, time.Time{})
	now := report(b, start.Add(30*time.Second), 201, 48.84998, 0, time.Time{})
	rows := snapshotAt(b, now).Services
	if rows[0].Status != Arrived || rows[1].Status != Waiting {
		t.Fatalf("arrival assigned to the wrong service: %+v", rows)
	}
	b.healthy = false
	checkStatus(t, b, now, Unavailable)
}

func TestMissingAndConflictingReportsDoNotShowArrival(t *testing.T) {
	b, start := newTestBoard(t)
	report(b, start, 201, 48.84998, 0, time.Time{})
	arrival := report(b, start.Add(10*time.Second), 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, arrival, Arrived)

	later := arrival.Add(time.Second)
	vehicle := busminder.Vehicle{TripID: 101, BusID: 201}
	b.receive(later, []busminder.Update{{GPS: &busminder.Position{
		Vehicle:    vehicle,
		ObservedAt: start, Latitude: 48.84500, Longitude: 2.35,
	}}})
	checkStatus(t, b, later, Arrived)
	report(b, later, 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, report(b, later, 202, 48.84500, 0, time.Time{}), Unavailable)

	expiry := later.Add(b.cfg.BusMinder.StaleAfter)
	b.receive(expiry, nil)
	snapshot := snapshotAt(b, expiry)
	if snapshot.Feed != FeedLive || snapshot.Services[0].Status != Unavailable {
		t.Fatalf("heartbeat made an old position live: %+v", snapshot)
	}
}

func TestOperatingPeriodControlsTrackingAndKeepsExpectedServices(t *testing.T) {
	b, start := newTestBoard(t)
	b.cfg.Window = config.Window{
		Opens: "15:15", Closes: "16:45", Days: []string{"mon", "tue", "wed", "thu", "fri"},
		DateRanges:    []config.DateRange{{From: "2026-12-07", Through: "2026-12-11"}},
		ExcludedDates: []string{"2026-12-10"},
	}
	b.cfg.Services[0].BoardingPoint = "A"
	b.cfg.Services[0].ScheduledDeparture = "16:00"
	for _, now := range []time.Time{
		start.Add(-16 * time.Minute), start.Add(75 * time.Minute),
		start.AddDate(0, 0, 2), start.AddDate(0, 0, 4), start.AddDate(0, 0, 6),
	} {
		snapshot := snapshotAt(b, now)
		if snapshot.Feed != FeedPaused || len(snapshot.Services) != 1 || snapshot.Services[0].Status != Waiting {
			t.Errorf("outside operating hours at %s: %+v", now, snapshot)
		} else if row := snapshot.Services[0]; row.Name != "Glassworks" || row.BoardingPoint != "A" ||
			row.ScheduledDeparture == nil || row.ScheduledDeparture.Format("15:04") != "16:00" {
			t.Errorf("operating hours changed the passenger information: %+v", row)
		}
	}

	report(b, start, 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, report(b, start.Add(10*time.Second), 201, 48.84998, 0, time.Time{}), Arrived)
	tomorrow := start.AddDate(0, 0, 1)
	b.receive(tomorrow, nil)
	checkStatus(t, b, tomorrow, Waiting)
}

func TestPausingTrackingKeepsFreshArrivalsUntilExpiry(t *testing.T) {
	b, start := newTestBoard(t)
	b.cfg.Window = config.Window{Opens: "15:00", Closes: "15:31"}
	closeAt := start.Add(time.Minute)
	report(b, closeAt.Add(-11*time.Second), 201, 48.84998, 0, time.Time{})
	arrived := report(b, closeAt.Add(-time.Second), 201, 48.84998, 0, time.Time{})
	snapshot, next, _ := b.Watch(closeAt)
	expiry := arrived.Add(b.cfg.BusMinder.StaleAfter)
	if snapshot.Feed != FeedPaused || snapshot.Services[0].Status != Arrived || !next.Equal(expiry) {
		t.Fatalf("at closing: %+v, next update %v", snapshot, next)
	}
	checkStatus(t, b, expiry, Unavailable)
	checkStatus(t, b, start.AddDate(0, 0, 1), Unavailable)
}

func TestPauseCannotRestoreALostArrival(t *testing.T) {
	b, start := newTestBoard(t)
	b.cfg.Window = config.Window{Opens: "15:00", Closes: "15:31"}
	report(b, start.Add(30*time.Second), 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, report(b, start.Add(40*time.Second), 201, 48.84998, 0, time.Time{}), Arrived)
	b.healthy = false
	checkStatus(t, b, start.Add(50*time.Second), Unavailable)
	checkStatus(t, b, start.Add(time.Minute), Unavailable)
}

func TestTrackingWithoutOperatingPeriod(t *testing.T) {
	for _, hour := range []int{5, 21} {
		b, day := newTestBoard(t)
		b.cfg.Services[0].ScheduledDeparture = "15:55"
		now := time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, day.Location())
		report(b, now, 201, 48.84998, 0, time.Time{})
		checkStatus(t, b, report(b, now.Add(10*time.Second), 201, 48.84998, 0, time.Time{}), Arrived)
	}
}

func TestPollingWindowAcceptsFreshObservationsMadeBeforeOpening(t *testing.T) {
	b, opening := newTestBoard(t)
	b.cfg.Window = config.Window{Opens: "15:30", Closes: "17:00"}
	vehicle := busminder.Vehicle{TripID: 101, BusID: 201}
	b.receive(opening, []busminder.Update{{GPS: &busminder.Position{
		Vehicle: vehicle, ObservedAt: opening.Add(-time.Second), Latitude: 48.84998, Longitude: 2.35,
	}}})
	checkStatus(t, b, report(b, opening.Add(5*time.Second), 201, 48.84998, 0, time.Time{}), Arrived)
}

func TestOvernightReportsUseTheOpeningServiceDate(t *testing.T) {
	b, afternoon := newTestBoard(t)
	b.cfg.Window.Opens = "23:45"
	b.cfg.Window.Closes = "00:30"
	b.cfg.Services[0].ScheduledDeparture = "00:15"
	start := time.Date(afternoon.Year(), afternoon.Month(), afternoon.Day(), 23, 59, 50, 0, afternoon.Location())
	report(b, start, 201, 48.84998, 0, time.Time{})
	report(b, start.Add(10*time.Second), 201, 48.84998, 0, time.Time{})
	afterMidnight := start.Add(15 * time.Second)
	checkStatus(t, b, afterMidnight, Arrived)
	departure := snapshotAt(b, afterMidnight.UTC()).Services[0].ScheduledDeparture
	if departure == nil || departure.Format(time.RFC3339) != "2026-12-09T00:15:00+01:00" {
		t.Fatalf("scheduled departure after midnight = %v", departure)
	}
	closing := start.Add(30*time.Minute + 10*time.Second)
	report(b, closing.Add(-11*time.Second), 201, 48.84998, 0, time.Time{})
	last := report(b, closing.Add(-time.Second), 201, 48.84998, 0, time.Time{})
	checkStatus(t, b, closing, Arrived)
	if got := snapshotAt(b, closing).Services[0].ScheduledDeparture; got == nil || !got.Equal(*departure) {
		t.Fatalf("closing changed the departure of an arrived service to %v", got)
	}
	checkStatus(t, b, last.Add(b.cfg.BusMinder.StaleAfter), Waiting)
}

func TestWatchPublishesChangesAndSchedulesExpiry(t *testing.T) {
	b, start := newTestBoard(t)
	_, _, before := b.Watch(start)
	b.receive(start, nil)
	select {
	case <-before:
	default:
		t.Fatal("initial provider contact did not wake the stream")
	}

	_, _, afterContact := b.Watch(start)
	b.receive(start.Add(time.Second), nil)
	select {
	case <-afterContact:
		t.Fatal("an unchanged provider heartbeat woke the stream")
	default:
	}

	observedAt := report(b, start.Add(2*time.Second), 201, 48.84499, 0, time.Time{})
	select {
	case <-afterContact:
	default:
		t.Fatal("a position update did not wake the stream")
	}

	_, next, _ := b.Watch(observedAt.Add(10 * time.Second))
	if want := observedAt.Add(b.cfg.BusMinder.StaleAfter); !next.Equal(want) {
		t.Fatalf("next update at %v, want expiry at %v", next, want)
	}
	checkStatus(t, b, next, Unavailable)
}

func newTestBoard(t *testing.T) (*Board, time.Time) {
	t.Helper()
	location, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		BusMinder: config.BusMinder{StaleAfter: 45 * time.Second},
		CollectionPoint: config.CollectionPoint{
			Latitude: 48.85, Longitude: 2.35, ArrivalRadiusM: 60, ApproachRadiusM: 1800,
		},
		Services: []config.Service{{Name: "Glassworks", TripID: 101}},
	}
	return New(cfg, location), time.Date(2026, 12, 8, 15, 30, 0, 0, location)
}

func report(b *Board, at time.Time, busID int, lat float64, lastStop int, departed time.Time) time.Time {
	vehicle := busminder.Vehicle{TripID: 101, BusID: busID}
	b.receive(at, []busminder.Update{{GPS: &busminder.Position{
		Vehicle:    vehicle,
		ObservedAt: at, Latitude: lat, Longitude: 2.35, LastStopID: lastStop, LastDepartureAt: departed,
	}}})
	return at
}

func checkStatus(t *testing.T, b *Board, now time.Time, want Status) {
	t.Helper()
	if got := snapshotAt(b, now).Services[0].Status; got != want {
		t.Errorf("at %s got %q, want %q", now.Format(time.RFC3339), got, want)
	}
}

func snapshotAt(b *Board, now time.Time) Snapshot {
	snapshot, _, _ := b.Watch(now)
	return snapshot
}
