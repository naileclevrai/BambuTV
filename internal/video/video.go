// Package video pilote go2rtc, qui convertit le RTSPS de la P2S en WebRTC,
// MSE ou HLS sans réencodage. go2rtc n'écoute que sur la boucle locale.
package video

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/naileclevrai/bambutv/internal/config"
)

const stream = "p2s"

type Server struct {
	bin, api, source, confPath string
	conf                       []byte
}

func New(c config.Config) (*Server, error) {
	bin, err := findBinary(c.Go2RTC)
	if err != nil {
		return nil, err
	}
	lanIP := c.LanIP
	if lanIP == "" {
		if lanIP, err = localIP(c.PrinterIP); err != nil {
			return nil, fmt.Errorf("adresse locale introuvable, renseigne LAN_IP : %w", err)
		}
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	s := &Server{bin: bin, api: fmt.Sprintf("127.0.0.1:%d", port), source: c.VideoSource}
	if s.source == "" {
		s.source = "rtspx://" + url.UserPassword("bblp", c.AccessCode).String() + "@" + net.JoinHostPort(c.PrinterIP, "322") + "/streaming/live/1"
	}
	// La source, qui contient le code d'accès, passe par l'environnement du
	// processus : elle n'est ni sur disque ni dans la ligne de commande.
	s.conf, _ = json.Marshal(map[string]any{
		"app": map[string]any{"modules": []string{"api", "ws", "rtsp", "webrtc", "mp4", "hls"}},
		"log": map[string]any{"level": "warn", "format": "text"},
		"api": map[string]any{
			"listen": s.api,
			"allow_paths": []string{"/api/ws", "/api/hls/playlist.m3u8", "/api/hls/segment.ts",
				"/api/hls/init.mp4", "/api/hls/segment.m4s"},
		},
		"rtsp": map[string]any{"listen": ""},
		"webrtc": map[string]any{
			"listen":      fmt.Sprintf(":%d", c.WebRTCPort),
			"candidates":  []string{net.JoinHostPort(lanIP, fmt.Sprint(c.WebRTCPort))},
			"filters":     map[string]any{"candidates": []string{}},
			"ice_servers": []any{}, // aucun serveur STUN : tout reste sur le réseau local
		},
		"streams": map[string]any{stream: "${VIDEO_SOURCE_URL}"},
	})
	slog.Info("vidéo prête", "adresse", lanIP, "port", c.WebRTCPort)
	return s, nil
}

// Run relance go2rtc s'il s'arrête.
func (s *Server) Run(ctx context.Context) {
	dir, err := os.MkdirTemp("", "bambu-tv-")
	if err != nil {
		slog.Error("dossier temporaire indisponible, vidéo désactivée", "erreur", err)
		return
	}
	defer os.RemoveAll(dir)
	s.confPath = filepath.Join(dir, "go2rtc.yaml")
	if err := os.WriteFile(s.confPath, s.conf, 0o600); err != nil {
		slog.Error("configuration vidéo impossible à écrire", "erreur", err)
		return
	}
	for ctx.Err() == nil {
		err := s.runOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		slog.Error("go2rtc arrêté, relance dans 3 s", "erreur", err)
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (s *Server) runOnce(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, s.bin, "-config", s.confPath)
	cmd.Env = append(os.Environ(), "VIDEO_SOURCE_URL="+s.source)
	cmd.WaitDelay = 3 * time.Second
	pr, pw := io.Pipe()
	defer pw.Close()
	cmd.Stdout, cmd.Stderr = pw, pw
	go func() {
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			slog.Warn("go2rtc", "message", strings.ReplaceAll(sc.Text(), s.source, "***"))
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	return runTied(cmd)
}

// Handler n'expose que la lecture du flux de la P2S. La source est imposée ici :
// un navigateur ne peut ni choisir une autre source, ni atteindre l'API go2rtc.
func (s *Server) Handler() http.Handler {
	target := &url.URL{Scheme: "http", Host: s.api}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			in := r.In.URL
			r.Out.URL = &url.URL{Scheme: target.Scheme, Host: target.Host}
			q := url.Values{}
			if strings.HasSuffix(in.Path, "/ws") {
				r.Out.URL.Path = "/api/ws"
				q.Set("src", stream)
			} else {
				r.Out.URL.Path = "/api/hls/" + r.In.PathValue("file")
				for _, k := range []string{"id", "n"} {
					if v := in.Query().Get(k); v != "" {
						q.Set(k, v)
					}
				}
			}
			r.Out.URL.RawQuery = q.Encode()
			r.Out.Host = r.In.Host // nécessaire au contrôle d'origine du WebSocket
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			slog.Debug("proxy vidéo", "erreur", err)
			http.Error(w, "service vidéo indisponible", http.StatusBadGateway)
		},
	}
	mux := http.NewServeMux()
	mux.Handle("GET /api/video/ws", proxy)
	mux.Handle("GET /api/video/hls/{file}", proxy)
	return mux
}

func findBinary(path string) (string, error) {
	if path != "" {
		return exec.LookPath(path)
	}
	name := "go2rtc"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if exe, err := os.Executable(); err == nil {
		p := filepath.Join(filepath.Dir(exe), name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("go2rtc introuvable : place %s à côté de l'application ou renseigne GO2RTC_PATH", name)
	}
	return p, nil
}

// localIP donne l'adresse de l'interface qui mène à l'imprimante (aucun paquet émis).
func localIP(peer string) (string, error) {
	c, err := net.Dial("udp", net.JoinHostPort(peer, "9"))
	if err != nil {
		return "", err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
