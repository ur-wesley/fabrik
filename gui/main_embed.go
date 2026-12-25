//go:build server && !headless

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/embedserver"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// embedInnerWriteTimeout replaces Wails' 30 s default so long binding calls
// (and long-poll/stream responses) survive.
const embedInnerWriteTimeout = 24 * time.Hour

// runEntry is the `server` build entry point: the gated embed server, no
// window, tray, dock or deep links.
func runEntry() error {
	return runEmbed(os.Args[1:], os.Stdout)
}

func runEmbed(args []string, stdout io.Writer) error {
	cmd := "start"
	if len(args) > 0 {
		if len(args) > 1 {
			return errors.New("usage: fabrik-embed [start|url]")
		}
		cmd = args[0]
	}
	switch cmd {
	case "", "start":
		return startEmbedServer(context.Background(), stdout)
	case "url":
		dir, err := serverDir()
		if err != nil {
			return err
		}
		u, err := embedserver.ReadLoginURL(dir)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, u)
		return err
	default:
		return fmt.Errorf("unknown command %q (usage: fabrik-embed [start|url])", cmd)
	}
}

func embedWailsServerOptions(port int) application.ServerOptions {
	return application.ServerOptions{
		Host:            "127.0.0.1",
		Port:            port,
		ReadTimeout:     embedInnerWriteTimeout,
		WriteTimeout:    embedInnerWriteTimeout,
		IdleTimeout:     embedInnerWriteTimeout,
		ShutdownTimeout: 5 * time.Second,
	}
}

func pickLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("embed server: pick inner port: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port, nil
}

// startEmbedServer runs the gated loopback server. It never degrades: a busy
// engine lock, an unusable server dir or a taken port is a hard error.
func startEmbedServer(ctx context.Context, stdout io.Writer) error {
	dir, err := serverDir()
	if err != nil {
		return fmt.Errorf("fabrik embed: %w", err)
	}
	releaseRaw, holder, err := remoteserver.AcquireEngineLock(dir, "gui")
	if err != nil {
		if errors.Is(err, remoteserver.ErrEngineLocked) {
			return fmt.Errorf("fabrik embed: engine lock is busy: holder pid=%d kind=%s since=%s",
				holder.PID, holder.Kind, holder.Since.UTC().Format(time.RFC3339))
		}
		return fmt.Errorf("fabrik embed: engine lock: %w", err)
	}
	var releaseOnce sync.Once
	releaseLock := func() { releaseOnce.Do(releaseRaw) }
	defer releaseLock()

	innerPort, err := pickLoopbackPort()
	if err != nil {
		return err
	}
	innerHeader, innerToken, err := embedserver.NewInnerCredentials()
	if err != nil {
		return err
	}

	gate, err := embedserver.New(embedserver.Options{
		Dir:         dir,
		Upstream:    fmt.Sprintf("127.0.0.1:%d", innerPort),
		InnerHeader: innerHeader,
		InnerToken:  innerToken,
	})
	if err != nil {
		return err
	}
	if err := gate.Start(); err != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = gate.Shutdown(shutdownCtx)
		cancel()
		return err
	}

	appHost := NewApp(gate.Events())
	appHost.eventSink = gate.Events()
	appHost.engineRelease = releaseLock
	appHost.startEngine()
	appHost.Share.autoStart()

	// Wails options must win over any ambient WAILS_SERVER_* override.
	_ = os.Unsetenv("WAILS_SERVER_HOST")
	_ = os.Unsetenv("WAILS_SERVER_PORT")

	wailsApp := newEmbedWailsApp(appHost, innerPort, embedserver.InnerMiddleware(innerHeader, innerToken))
	// No window, tray, dock, single instance or deep links in embed mode.
	appHost.BindRuntime(wailsApp, nil, nil, nil, appIcon)

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = gate.Shutdown(shutdownCtx)
			cancel()
			appHost.Shutdown()
			// Like the desktop app (gui/app.go Shutdown), leave the shared
			// `fabrik mcp serve` daemon running: other agent sessions use it.
			releaseLock()
		})
	}
	defer cleanup()

	errCh := make(chan error, 1)
	go func() { errCh <- wailsApp.Run() }()

	innerAddr := fmt.Sprintf("127.0.0.1:%d", innerPort)
	waitCtx, waitCancel := context.WithTimeout(ctx, 20*time.Second)
	exited, err := waitLoopback(waitCtx, innerAddr, errCh)
	waitCancel()
	if err != nil {
		if !exited {
			_ = quitWails(wailsApp, errCh, 10*time.Second)
		}
		return err
	}
	// Print only the origin, never the secret or login URL.
	_, _ = fmt.Fprintf(stdout, "fabrik embed: listening on %s\n", gate.Origin())

	select {
	case runErr := <-errCh:
		return wrapEmbedRunError(runErr)
	case <-ctx.Done():
		return quitWails(wailsApp, errCh, 15*time.Second)
	}
}

func newEmbedWailsApp(appHost *App, port int, middleware application.Middleware) *application.App {
	return application.New(application.Options{
		Name:        "Fabrik",
		Description: "Fabrik Desktop GUI — Kanban, Memory, and Code Lookup",
		Icon:        appIcon,
		Logger:      slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Services:    appHost.Services(),
		Assets: application.AssetOptions{
			Handler:        application.AssetFileServerFS(newEmbeddedAssetFS(assets)),
			Middleware:     middleware,
			DisableLogging: true,
		},
		Server: embedWailsServerOptions(port),
	})
}

// quitWails stops the inner server and waits for its Run result.
func quitWails(app *application.App, errCh <-chan error, timeout time.Duration) error {
	app.Quit()
	select {
	case runErr := <-errCh:
		return wrapEmbedRunError(runErr)
	case <-time.After(timeout):
		return errors.New("fabrik embed: timed out stopping the inner Wails server")
	}
}

func wrapEmbedRunError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("fabrik embed: %w", err)
}

func waitLoopback(ctx context.Context, addr string, errCh <-chan error) (exited bool, err error) {
	for {
		select {
		case runErr := <-errCh:
			if runErr == nil {
				runErr = errors.New("exited before listening")
			}
			return true, fmt.Errorf("fabrik embed: inner Wails server: %w", runErr)
		case <-ctx.Done():
			return false, fmt.Errorf("fabrik embed: inner Wails listener %s did not become ready: %w", addr, ctx.Err())
		default:
		}
		conn, derr := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if derr == nil {
			_ = conn.Close()
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, fmt.Errorf("fabrik embed: inner Wails listener %s did not become ready: %w", addr, derr)
		case <-time.After(50 * time.Millisecond):
		}
	}
}
