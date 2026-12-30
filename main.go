// BambuTV : surveillance locale d'une Bambu Lab P2S sur Smart TV.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/naileclevrai/bambutv/internal/config"
	"github.com/naileclevrai/bambutv/internal/printer"
	"github.com/naileclevrai/bambutv/internal/video"
	"github.com/naileclevrai/bambutv/internal/web"
)

func main() {
	env := flag.String("env", "", "chemin du fichier .env")
	health := flag.String("health", "", "teste l'URL donnée puis quitte (utilisé par Docker)")
	flag.Parse()
	if *health != "" {
		c := http.Client{Timeout: 4 * time.Second}
		if r, err := c.Get(*health); err != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	if err := run(envPath(*env)); err != nil {
		fmt.Fprintln(os.Stderr, "\nDémarrage impossible :\n"+err.Error())
		os.Exit(1)
	}
}

// envPath cherche .env dans le dossier courant, puis à côté de l'exécutable.
func envPath(p string) string {
	if p != "" {
		return p
	}
	if _, err := os.Stat(".env"); err == nil {
		return ".env"
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), ".env")
	}
	return ".env"
}

func run(env string) error {
	cfg, err := config.Load(env)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.HTTPPort))
	if err != nil {
		return err
	}
	vid, err := video.New(cfg)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pr := printer.New(cfg.PrinterIP, cfg.Serial, cfg.AccessCode)
	srv := &http.Server{
		Handler:           web.Handler(pr, vid.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	var wg sync.WaitGroup
	wg.Go(func() { pr.Run(ctx) })
	wg.Go(func() { vid.Run(ctx) })
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
		_ = srv.Close()
	}()
	slog.Info("dashboard prêt", "port", cfg.HTTPPort)
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	stop()
	wg.Wait()
	return nil
}
