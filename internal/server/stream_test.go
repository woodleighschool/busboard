package server

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/woodleighschool/busboard/internal/board"
	"github.com/woodleighschool/busboard/internal/config"
)

func TestBoardResponseStartsWithCurrentSnapshot(t *testing.T) {
	b := board.New(config.Config{
		Title:    "Bus services",
		Services: []config.Service{{Name: "Riverside", BoardingPoint: "A", BoardingColor: "#386ca9"}},
	}, time.UTC)
	handler, _ := New(b, fstest.MapFS{})
	server := httptest.NewServer(handler)
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/board", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" ||
		res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("unexpected board stream response: %s %v", res.Status, res.Header)
	}
	reader := bufio.NewReader(res.Body)
	if event, err := reader.ReadString('\n'); err != nil || event != "event: snapshot\n" {
		t.Fatalf("first SSE event = %q, %v", event, err)
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	payload, ok := strings.CutPrefix(line, "data: ")
	if !ok {
		t.Fatalf("first frame does not contain a snapshot: %q", line)
	}
	var state boardSnapshotEvent
	if err := json.Unmarshal([]byte(payload), &state); err != nil {
		t.Fatal(err)
	}
	if state.Type != "snapshot" || state.Feed != board.FeedUnavailable || len(state.Services) != 1 ||
		state.Services[0].Name != "Riverside" || state.Services[0].BoardingColor != "#386ca9" ||
		state.Services[0].Status != board.Unavailable || state.Services[0].ScheduledDeparture != nil {
		t.Fatalf("unexpected snapshot: %+v", state)
	}
	if end, err := reader.ReadString('\n'); err != nil || end != "\n" {
		t.Fatalf("snapshot has no SSE frame delimiter: %q, %v", end, err)
	}
}

func TestOpenStreamReportsWindowChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := board.New(config.Config{
			Window:   config.Window{Opens: "00:01", Closes: "12:00"},
			Services: []config.Service{{Name: "Riverside", TripID: 101}},
		}, time.UTC)
		// The test clock starts at midnight. Keep the same connection open
		// across the start of tracking, with no upstream connection yet.
		ctx, cancel := context.WithTimeout(t.Context(), 61*time.Second)
		defer cancel()
		var feeds []board.FeedStatus
		var heartbeat bool
		streamBoard(ctx, b, func(message sse.Message) error {
			switch event := message.Data.(type) {
			case boardSnapshotEvent:
				feeds = append(feeds, event.Feed)
			case pingEvent:
				heartbeat = true
			}
			return nil
		})
		if !heartbeat || !slices.Equal(feeds, []board.FeedStatus{board.FeedPaused, board.FeedUnavailable}) {
			t.Fatalf("stream sent feed states %v, heartbeat %t", feeds, heartbeat)
		}
	})
}
