package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/listen"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func newListenCmd() *cobra.Command {
	var addr string
	var jsonOnly bool
	cmd := &cobra.Command{
		Use:   "listen",
		Short: "Loopback SSE for local GUI refresh",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgPath, err := store.ListenJSONPath()
			if err != nil {
				return err
			}
			srv, err := listen.NewServer(addr, cfgPath, listenIssueAPI{})
			if errors.Is(err, listen.ErrAlreadyRunning) {
				return err
			}
			if err != nil {
				return err
			}

			cfg := srv.Config()
			line, err := json.Marshal(cfg)
			if err != nil {
				closeQuiet(srv)
				return err
			}
			writeOutLn(cmd, string(line))

			sigCh := make(chan os.Signal, 1)
			signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
			defer signal.Stop(sigCh)
			errCh := make(chan error, 1)
			go func() { errCh <- srv.Serve() }()

			select {
			case <-sigCh:
				closeQuiet(srv)
				return nil
			case <-cmd.Context().Done():
				closeQuiet(srv)
				return nil
			case err := <-errCh:
				closeQuiet(srv)
				if err != nil && !errors.Is(err, http.ErrServerClosed) {
					return err
				}
				return nil
			}
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "127.0.0.1:0", "loopback listen address")
	cmd.Flags().BoolVar(&jsonOnly, "json", false, "machine-readable output (print config JSON only)")
	// jsonOnly is spec-compat: the single JSON line is always printed.
	_ = jsonOnly
	return cmd
}
