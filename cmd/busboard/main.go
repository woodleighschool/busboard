package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"github.com/spf13/cobra"
	"github.com/woodleighschool/busboard/internal/app"
	"github.com/woodleighschool/busboard/internal/buildinfo"
	"github.com/woodleighschool/busboard/internal/config"
	"github.com/woodleighschool/busboard/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := rootCommand().ExecuteContext(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "busboard",
		Short:         "Display live BusMinder arrivals at a collection point",
		Version:       buildinfo.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.LoadRuntime()
			if err != nil {
				return err
			}
			logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
			return app.Run(cmd.Context(), cfg, web.DistDirFS, logger)
		},
	}
	root.AddCommand(openAPICommand())
	return root
}
