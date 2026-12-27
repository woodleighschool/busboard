package server

import (
	"context"
	"net/http"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/sse"
	"github.com/woodleighschool/busboard/internal/board"
)

type pingEvent struct {
	Type string `json:"type" enum:"ping"`
}

type boardSnapshotEvent struct {
	board.Snapshot

	Type string `json:"type" enum:"snapshot"`
}

func registerBoard(api huma.API, b *board.Board) {
	sse.Register(api, huma.Operation{
		OperationID: "stream-board",
		Method:      http.MethodGet,
		Path:        "/api/board",
		Summary:     "Stream board",
		Middlewares: huma.Middlewares{streamHeaders},
	}, map[string]any{
		"ping":     pingEvent{},
		"snapshot": boardSnapshotEvent{},
	}, func(ctx context.Context, _ *struct{}, send sse.Sender) {
		streamBoard(ctx, b, send)
	})
	setBoardStreamResponseSchema(api)
}

// The generated client yields the data payload of each event.
func setBoardStreamResponseSchema(api huma.API) {
	spec := api.OpenAPI()
	operation := spec.Paths["/api/board"].Get
	operation.Responses["200"].Content["text/event-stream"].Schema = &huma.Schema{
		Title: "Board events",
		OneOf: []*huma.Schema{
			spec.Components.Schemas.Schema(reflect.TypeFor[pingEvent](), true, "ping"),
			spec.Components.Schemas.Schema(reflect.TypeFor[boardSnapshotEvent](), true, "snapshot"),
		},
	}
}

func streamHeaders(ctx huma.Context, next func(huma.Context)) {
	ctx.SetHeader("Cache-Control", "no-store")
	ctx.SetHeader("X-Accel-Buffering", "no")
	if ctx.Method() == http.MethodHead {
		ctx.SetHeader("Content-Type", "text/event-stream")
		ctx.SetStatus(http.StatusOK)
		return
	}
	next(ctx)
}

func streamBoard(ctx context.Context, b *board.Board, send sse.Sender) {
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	deadline := time.NewTimer(0)
	defer deadline.Stop()

	var changed <-chan struct{}
	var previous *board.Snapshot
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			if err := send.Data(pingEvent{Type: "ping"}); err != nil {
				return
			}
			continue
		case <-changed:
		case <-deadline.C:
		}

		snapshot, next, signal := b.Watch(time.Now())
		changed = signal
		deadline.Reset(time.Until(next))
		if previous != nil && reflect.DeepEqual(*previous, snapshot) {
			continue
		}
		if err := send.Data(boardSnapshotEvent{Type: "snapshot", Snapshot: snapshot}); err != nil {
			return
		}
		previous = &snapshot
	}
}
