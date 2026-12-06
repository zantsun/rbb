// Command rbb is a headless build of Rust Big Brother used for debugging: it
// connects read-only to the active server's WebRCON endpoint and prints the
// console and chat streams. The GUI build lives in the module root.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/zantsun/rbb/internal/config"
	"github.com/zantsun/rbb/internal/logfile"
	"github.com/zantsun/rbb/internal/parser"
	"github.com/zantsun/rbb/internal/rcon"
	"github.com/zantsun/rbb/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	active, ok := cfg.Active()
	if !ok {
		path, _ := config.Path()
		fmt.Fprintf(os.Stderr, "No active server configured. Add one via the GUI or edit %s\n", path)
		return nil
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel(cfg.LogLevel)}))

	dir, err := config.Dir()
	if err != nil {
		return err
	}
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	st, err := store.Open(filepath.Join(dataDir, "rbb.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	logDir := filepath.Join(dir, "logs", active.ID)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		return fmt.Errorf("create log dir: %w", err)
	}
	logs := logfile.New(logDir, logfile.Options{
		MaxSizeMB:  cfg.LogMaxSizeMB,
		MaxBackups: cfg.LogMaxBackups,
		MaxAgeDays: cfg.LogMaxAgeDays,
		Compress:   cfg.LogCompress,
	})
	defer logs.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client := rcon.New(rcon.Options{
		Address:           active.Address,
		Password:          active.Password,
		TLS:               active.TLS,
		ReconnectDelay:    cfg.ReconnectDelay.D(),
		MaxReconnectDelay: cfg.MaxReconnectDelay.D(),
		WriteTimeout:      cfg.WriteTimeout.D(),
		PongTimeout:       cfg.PongTimeout.D(),
		PingInterval:      cfg.PingInterval.D(),
	}, logger)

	logger.Info("starting rust-big-brother (headless)", slog.String("server", active.Name), slog.String("address", active.Address))

	client.Run(ctx, func(msg rcon.Message) {
		ev := parser.Classify(msg, time.Now())
		if err := st.InsertLog(active.ID, ev); err != nil {
			logger.Warn("store log", slog.String("error", err.Error()))
		}
		if err := logs.Write(ev); err != nil {
			logger.Warn("write log file", slog.String("error", err.Error()))
		}
		switch ev.Kind {
		case parser.KindChat:
			if err := st.SeePlayer(active.ID, ev.SteamID, ev.Username, ev.Time); err != nil {
				logger.Warn("store player", slog.String("error", err.Error()))
			}
			fmt.Printf("[CHAT] %s (%s): %s\n", ev.Username, ev.SteamID, ev.Text)
		default:
			fmt.Printf("[CONSOLE] %s\n", ev.Text)
		}
	})

	logger.Info("shutting down")
	return nil
}

func logLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
