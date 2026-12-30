// Package web sert l'interface et la télémétrie (Server-Sent Events).
package web

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"time"
)

//go:embed static
var files embed.FS

type Source interface {
	Subscribe() (<-chan []byte, func())
}

func Handler(src Source, video http.Handler) http.Handler {
	static, _ := fs.Sub(files, "static")
	fsrv := http.FileServerFS(static)
	mux := http.NewServeMux()
	mux.Handle("GET /api/video/", video)
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { events(w, r, src) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' ws: wss:; media-src 'self' blob: data:; img-src 'self' data:; style-src 'self' 'unsafe-inline'")
		fsrv.ServeHTTP(w, r)
	})
	return mux
}

func events(w http.ResponseWriter, r *http.Request, src Source) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	ch, cancel := src.Subscribe()
	defer cancel()
	ping := time.NewTicker(10 * time.Second)
	defer ping.Stop()
	send := func(format string, a ...any) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprintf(w, format, a...); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !send("retry: 2000\n\n") {
		return
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case b := <-ch:
			if !send("data: %s\n\n", b) {
				return
			}
		case <-ping.C:
			if !send("event: ping\ndata: 1\n\n") {
				return
			}
		}
	}
}
