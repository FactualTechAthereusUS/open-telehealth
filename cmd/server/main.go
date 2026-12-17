package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/config"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/container"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/server"
)

// dualTimeHandler stamps every record with IST alongside the base UTC/GMT time,
// so lines are readable from India without mental timezone math.
type dualTimeHandler struct {
	slog.Handler
	ist *time.Location
}

func (h dualTimeHandler) Handle(ctx context.Context, r slog.Record) error {
	r.AddAttrs(slog.String("time_ist", r.Time.In(h.ist).Format("02 Jan 2006, 03:04:05 PM")))
	return h.Handler.Handle(ctx, r)
}
func (h dualTimeHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return dualTimeHandler{h.Handler.WithAttrs(attrs), h.ist}
}
func (h dualTimeHandler) WithGroup(name string) slog.Handler {
	return dualTimeHandler{h.Handler.WithGroup(name), h.ist}
}

// setupLogger routes slog through JSON lines in production and human-readable
// text locally. Every line carries `time` (GMT/UTC) + `time_ist`. Fields must
// stay PHI-free: IDs and technical values only — never patient names, emails,
// or intake answers. slog.SetDefault also reroutes the std `log` package, so
// legacy log.Printf calls emit through the same handler.
func setupLogger(env string) {
	ist, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		ist = time.FixedZone("IST", 5*3600+1800)
	}
	opts := func(level slog.Level) *slog.HandlerOptions {
		return &slog.HandlerOptions{
			Level: level,
			// Pin the base `time` field to UTC (GMT) regardless of server zone.
			ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
				if len(groups) == 0 && a.Key == slog.TimeKey {
					a.Value = slog.StringValue(a.Value.Time().UTC().Format("2006-01-02T15:04:05.000Z"))
				}
				return a
			},
		}
	}
	var h slog.Handler
	if env == "production" {
		h = slog.NewJSONHandler(os.Stdout, opts(slog.LevelInfo))
	} else {
		h = slog.NewTextHandler(os.Stdout, opts(slog.LevelDebug))
	}
	slog.SetDefault(slog.New(dualTimeHandler{h, ist}))
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	setupLogger(cfg.Server.Env)

	c, err := container.New(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize container: %v", err)
	}
	defer c.Close()

	log.Println("Connected to database")

	serviceCtx, serviceCancel := context.WithCancel(context.Background())
	defer serviceCancel()

	if err := c.StartServices(serviceCtx); err != nil {
		log.Fatalf("Failed to start services: %v", err)
	}

	srv := server.New(c)

	go func() {
		log.Printf("Server starting on %s", srv.Addr())
		if err := srv.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exited gracefully")
}
