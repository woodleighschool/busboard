package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/woodleighschool/busboard/internal/server"
)

func openAPICommand() *cobra.Command {
	var output string
	cmd := &cobra.Command{
		Use:   "openapi",
		Short: "Print the OpenAPI document for the API",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, api := server.New(nil, nil)
			payload, err := api.OpenAPI().YAML()
			if err != nil {
				return fmt.Errorf("encode openapi: %w", err)
			}
			if len(payload) == 0 || payload[len(payload)-1] != '\n' {
				payload = append(payload, '\n')
			}
			if output == "" || output == "-" {
				_, err := cmd.OutOrStdout().Write(payload)
				return err
			}
			return os.WriteFile(output, payload, 0o600)
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "write OpenAPI YAML to this path (default stdout)")
	return cmd
}
