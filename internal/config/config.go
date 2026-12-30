// Package config lit la configuration depuis .env et l'environnement.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	PrinterIP  string
	Serial     string
	AccessCode string
	HTTPPort   int
	WebRTCPort int
	LanIP      string
	Go2RTC     string
	// VideoSource remplace la caméra de la P2S (diagnostic uniquement).
	VideoSource string
}

// Load lit le fichier path s'il existe ; les variables d'environnement priment.
func Load(path string) (Config, error) {
	vals := map[string]string{}
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
			if line == "" || line[0] == '#' {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				return Config{}, fmt.Errorf("%s ligne %d : format attendu CLE=valeur", path, n)
			}
			vals[strings.TrimSpace(k)] = unquote(strings.TrimSpace(v))
		}
		if err := sc.Err(); err != nil {
			return Config{}, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}

	get := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		if v := vals[k]; v != "" {
			return v
		}
		return def
	}

	c := Config{
		PrinterIP:   get("PRINTER_IP", ""),
		Serial:      strings.ToUpper(get("PRINTER_SERIAL", "")),
		AccessCode:  get("PRINTER_ACCESS_CODE", ""),
		LanIP:       get("LAN_IP", ""),
		Go2RTC:      get("GO2RTC_PATH", ""),
		VideoSource: get("VIDEO_SOURCE", ""),
	}

	var errs []error
	port := func(k, def string) int {
		p, err := strconv.Atoi(get(k, def))
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("%s doit être un port entre 1 et 65535", k))
		}
		return p
	}
	c.HTTPPort = port("HTTP_PORT", "8080")
	c.WebRTCPort = port("WEBRTC_PORT", "8555")

	if net.ParseIP(c.PrinterIP) == nil {
		errs = append(errs, errors.New("PRINTER_IP est vide ou n'est pas une adresse IP"))
	}
	if c.Serial == "" {
		errs = append(errs, errors.New("PRINTER_SERIAL est vide"))
	}
	if strings.ContainsAny(c.Serial, "/+#") {
		errs = append(errs, errors.New("PRINTER_SERIAL contient un caractère interdit"))
	}
	if c.AccessCode == "" {
		errs = append(errs, errors.New("PRINTER_ACCESS_CODE est vide (écran de la P2S : Réglages > LAN Only)"))
	}
	if c.LanIP != "" && net.ParseIP(c.LanIP) == nil {
		errs = append(errs, errors.New("LAN_IP n'est pas une adresse IP"))
	}
	return c, errors.Join(errs...)
}

func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}
