package printer

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"testing"

	"github.com/naileclevrai/bambutv/internal/config"
	"github.com/naileclevrai/bambutv/internal/video"
	"github.com/naileclevrai/bambutv/internal/web"
)

// TestBanc sert l'interface face à une imprimante de test (voir README, « Développement »).
// Il ne tourne que si BANC_PORT est défini et ne fait pas partie de l'application.
func TestBanc(t *testing.T) {
	port := os.Getenv("BANC_PORT")
	if port == "" {
		t.Skip("BANC_PORT non défini")
	}
	webrtc := 18555
	if port != "18080" {
		webrtc++ // deux bancs peuvent tourner ensemble
	}
	addr, pool, _ := broker(t, "BANC", "banc")
	c := New("127.0.0.1", "BANC", "banc")
	c.addr, c.roots = "ssl://"+addr, pool
	v, err := video.New(config.Config{PrinterIP: "127.0.0.1", LanIP: "127.0.0.1", WebRTCPort: webrtc,
		Go2RTC: os.Getenv("GO2RTC_PATH"), VideoSource: os.Getenv("VIDEO_SOURCE")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go c.Run(ctx)
	go v.Run(ctx)
	t.Fatal(http.ListenAndServe("127.0.0.1:"+port, web.Handler(c, v.Handler())))
}
