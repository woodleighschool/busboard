package app

import (
	"context"
	"io/fs"
	"log/slog"
	"time"

	"github.com/woodleighschool/busboard/internal/board"
	"github.com/woodleighschool/busboard/internal/busminder"
	"github.com/woodleighschool/busboard/internal/config"
	"github.com/woodleighschool/busboard/internal/server"
)

func Run(ctx context.Context, cfg config.Runtime, assets fs.FS, logger *slog.Logger) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	b := board.New(cfg.Board, time.Local)
	go b.Run(ctx, logger, busminder.New(cfg.Board.BusMinder.Group))

	handler, _ := server.New(b, assets)
	return server.Serve(ctx, cfg.Listen, handler, logger)
}
