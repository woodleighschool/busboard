// Package busminder reads the event stream used by BusMinder's public route maps.
package busminder

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	HubURL     = "https://live.busminder.com.au/signalr"
	hubName    = "broadcasthub"
	idleLimit  = 35 * time.Second
	callLimit  = 8 * time.Second
	maxMessage = 256 * 1024
)

type Feed struct {
	client *http.Client
	url    string
	group  string
}

func New(group string) Feed {
	return Feed{
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:                 http.ProxyFromEnvironment,
				DialContext:           (&net.Dialer{Timeout: callLimit}).DialContext,
				ResponseHeaderTimeout: callLimit,
				TLSHandshakeTimeout:   callLimit,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		url:   HubURL,
		group: strings.ToLower(group),
	}
}

type Update struct {
	GPS *Position
	End *Vehicle
}

type Vehicle struct {
	TripID int `json:"TripId"`
	BusID  int `json:"BusId"`
}

type Position struct {
	Vehicle

	Latitude        float64
	Longitude       float64
	ObservedAt      time.Time
	LastStopID      int
	LastDepartureAt time.Time
}

type frame struct {
	Started int       `json:"S"`
	Closed  int       `json:"D"`
	Events  []message `json:"M"`
}

type message struct {
	Hub    string            `json:"H"`
	Method string            `json:"M"`
	Args   []json.RawMessage `json:"A"`
}

func (f Feed) Run(ctx context.Context, onFrame func([]Update)) error {
	query := url.Values{
		"clientProtocol": {"2.1"},
		"connectionData": {`[{"name":"broadcasthub"}]`},
	}
	var negotiation struct {
		Token string `json:"ConnectionToken"`
	}
	if err := f.call(ctx, "negotiate", query, nil, &negotiation); err != nil {
		return err
	}
	if negotiation.Token == "" {
		return errors.New("negotiate: missing connection token")
	}
	query.Set("connectionToken", negotiation.Token)
	query.Set("transport", "serverSentEvents")

	streamContext, cancel := context.WithCancel(ctx)
	defer cancel()
	body, err := f.request(streamContext, "connect", query, nil)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()

	frames := make(chan frame)
	readErr := make(chan error, 1)
	go func() { readErr <- readFrames(streamContext, body, frames) }()
	idle := time.NewTimer(callLimit)
	defer idle.Stop()
	first, err := start(ctx, frames, readErr, idle.C)
	if err != nil {
		return err
	}
	if err := f.register(ctx, query); err != nil {
		return err
	}

	onFrame(first.updates())
	idle.Reset(idleLimit)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-idle.C:
			return errors.New("event stream timed out")
		case err := <-readErr:
			return err
		case next := <-frames:
			if next.Closed != 0 {
				return errors.New("event stream closed by provider")
			}
			idle.Reset(idleLimit)
			onFrame(next.updates())
		}
	}
}

func start(ctx context.Context, frames <-chan frame, readErr <-chan error, timeout <-chan time.Time) (frame, error) {
	for {
		select {
		case <-ctx.Done():
			return frame{}, ctx.Err()
		case <-timeout:
			return frame{}, errors.New("connect: missing stream initialization")
		case err := <-readErr:
			return frame{}, err
		case first := <-frames:
			if first.Closed != 0 {
				return frame{}, errors.New("connect: stream closed by provider")
			}
			if first.Started == 1 {
				return first, nil
			}
		}
	}
}

func (f Feed) register(ctx context.Context, query url.Values) error {
	var started struct {
		Response string `json:"Response"`
	}
	if err := f.call(ctx, "start", query, nil, &started); err != nil {
		return err
	}
	if started.Response != "started" {
		return errors.New("start: unexpected acknowledgement")
	}
	command := struct {
		Hub    string   `json:"H"`
		Method string   `json:"M"`
		Args   []string `json:"A"`
		ID     string   `json:"I"`
	}{hubName, "Register", []string{f.group}, "0"}
	data, err := json.Marshal(command)
	if err != nil {
		return fmt.Errorf("register: %w", err)
	}
	var reply struct {
		ID    string `json:"I"`
		Error string `json:"E"`
	}
	if err := f.call(ctx, "send", query, url.Values{"data": {string(data)}}, &reply); err != nil {
		return err
	}
	if reply.ID != command.ID || reply.Error != "" {
		return errors.New("register: subscription rejected")
	}
	return nil
}

func (f Feed) call(ctx context.Context, operation string, query, form url.Values, dst any) error {
	ctx, cancel := context.WithTimeout(ctx, callLimit)
	defer cancel()
	body, err := f.request(ctx, operation, query, form)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if err := json.NewDecoder(io.LimitReader(body, maxMessage)).Decode(dst); err != nil {
		return fmt.Errorf("%s: invalid response", operation)
	}
	return nil
}

func (f Feed) request(ctx context.Context, operation string, query, form url.Values) (io.ReadCloser, error) {
	method := http.MethodGet
	if form != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, f.url+"/"+operation+"?"+query.Encode(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%s: invalid request", operation)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if operation == "connect" {
		req.Header.Set("Accept", "text/event-stream")
	}
	res, err := f.client.Do(req)
	if err != nil {
		// A url.Error can include the short-lived connection token.
		if requestErr, ok := errors.AsType[*url.Error](err); ok {
			err = requestErr.Err
		}
		return nil, fmt.Errorf("%s: %w", operation, err)
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		return nil, fmt.Errorf("%s: HTTP %d", operation, res.StatusCode)
	}
	if operation == "connect" {
		mediaType, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
		if mediaType != "text/event-stream" {
			_ = res.Body.Close()
			return nil, errors.New("connect: expected an event stream")
		}
	}
	return res.Body, nil
}

func readFrames(ctx context.Context, body io.Reader, frames chan<- frame) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), maxMessage)
	for scanner.Scan() {
		data, ok := strings.CutPrefix(scanner.Text(), "data:")
		data = strings.TrimSpace(data)
		if !ok || data == "initialized" {
			continue
		}
		var next frame
		if err := json.Unmarshal([]byte(data), &next); err != nil || data == "null" {
			return errors.New("event stream: invalid frame")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case frames <- next:
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("event stream: %w", err)
	}
	return io.EOF
}

func (f frame) updates() []Update {
	var updates []Update
	for _, m := range f.Events {
		if !strings.EqualFold(m.Hub, hubName) || len(m.Args) != 1 {
			continue
		}
		var packet string
		if json.Unmarshal(m.Args[0], &packet) != nil {
			continue
		}
		switch strings.ToLower(m.Method) {
		case "gps":
			if gps := parsePosition(packet); gps != nil {
				updates = append(updates, Update{GPS: gps})
			}
		case "end":
			var end Vehicle
			if json.Unmarshal([]byte(packet), &end) == nil && end.BusID > 0 && end.TripID > 0 {
				updates = append(updates, Update{End: &end})
			}
		}
	}
	return updates
}

func parsePosition(packet string) *Position {
	var gps struct {
		Vehicle

		Route           string `json:"Route"`
		ObservedMS      int64  `json:"GTS"`
		LastStopID      int    `json:"LSID"`
		LastDepartureMS int64  `json:"LSDT"`
	}
	if json.Unmarshal([]byte(packet), &gps) != nil || gps.BusID <= 0 || gps.TripID <= 0 || gps.ObservedMS <= 0 {
		return nil
	}
	lat, lng, ok := lastPoint(gps.Route)
	if !ok {
		return nil
	}
	position := &Position{
		Vehicle: gps.Vehicle, Latitude: lat, Longitude: lng,
		ObservedAt: time.UnixMilli(gps.ObservedMS), LastStopID: gps.LastStopID,
	}
	if gps.LastDepartureMS > 0 {
		position.LastDepartureAt = time.UnixMilli(gps.LastDepartureMS)
	}
	return position
}
