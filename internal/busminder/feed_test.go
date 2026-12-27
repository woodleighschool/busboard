package busminder

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFeedHandshakeAndEvents(t *testing.T) {
	wire, err := os.ReadFile("testdata/stream.sse")
	if err != nil {
		t.Fatal(err)
	}
	header, events, _ := strings.Cut(string(wire), "data: {}")
	started := make(chan struct{})
	registered := make(chan struct{})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validSessionRequest(r) {
			t.Errorf("unexpected SignalR session parameters for %s", r.URL.Path)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/negotiate":
			_, _ = io.WriteString(w, `{"ConnectionToken":"fixture +/="}`)
		case "/connect":
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			_, _ = io.WriteString(w, header)
			if err := http.NewResponseController(w).Flush(); err != nil {
				t.Error(err)
				return
			}
			select {
			case <-registered:
				_, _ = io.WriteString(w, "data: {}"+events)
			case <-r.Context().Done():
			}
		case "/start":
			_, _ = io.WriteString(w, `{"Response":"started"}`)
			close(started)
		case "/send":
			select {
			case <-started:
			default:
				t.Error("registration preceded stream start")
			}
			acknowledgeRegistration(t, w, r)
			close(registered)
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()

	feed := Feed{client: provider.Client(), url: provider.URL, group: "example-group"}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var updates []Update
	frames := 0
	err = feed.Run(ctx, func(batch []Update) {
		updates = append(updates, batch...)
		frames++
	})
	if !errors.Is(err, io.EOF) {
		t.Fatalf("Run = %v, want EOF", err)
	}
	if frames != 4 || len(updates) != 2 {
		t.Fatalf("got %d frames and %d updates, want 4 and 2", frames, len(updates))
	}
	if gps := updates[0].GPS; gps == nil || gps.TripID != 101 || gps.BusID != 201 ||
		gps.ObservedAt.UnixMilli() != 1704067200000 || gps.LastStopID != 301 ||
		gps.LastDepartureAt.UnixMilli() != 1704067190000 || gps.Latitude != 48.85 || gps.Longitude != 2.35 {
		t.Fatalf("unexpected GPS observation: %+v", gps)
	}
	if end := updates[1].End; end == nil || *end != (Vehicle{TripID: 101, BusID: 201}) {
		t.Fatalf("unexpected end event: %+v", end)
	}
}

func acknowledgeRegistration(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	if r.Method != http.MethodPost {
		t.Errorf("registration method = %s", r.Method)
	}
	var call struct {
		H, M, I string
		A       []string
	}
	data := r.FormValue("data")
	if err := json.Unmarshal([]byte(data), &call); err != nil || call.H != "broadcasthub" || call.M != "Register" ||
		len(call.A) != 1 || call.A[0] != "example-group" || call.I == "" {
		t.Errorf("registration payload = %q", data)
	}
	if err := json.MarshalWrite(w, map[string]string{"I": call.I}); err != nil {
		t.Error(err)
	}
}

func validSessionRequest(r *http.Request) bool {
	q := r.URL.Query()
	return r.Header.Get("Authorization") == "" && r.Header.Get("Cookie") == "" &&
		q.Get("clientProtocol") == "2.1" && q.Get("connectionData") == `[{"name":"broadcasthub"}]` &&
		(r.URL.Path == "/negotiate" || (q.Get("connectionToken") == "fixture +/=" && q.Get("transport") == "serverSentEvents"))
}

func TestRequestErrorsOmitConnectionToken(t *testing.T) {
	provider := httptest.NewServer(http.NotFoundHandler())
	provider.Close()
	feed := Feed{url: provider.URL, client: provider.Client()}
	_, err := feed.request(t.Context(), "start", url.Values{"connectionToken": {"fixture-token"}}, nil)
	if err == nil || strings.Contains(err.Error(), "fixture-token") {
		t.Fatalf("request error exposed connection token or was nil: %v", err)
	}
}
