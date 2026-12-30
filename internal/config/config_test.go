package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func load(t *testing.T, s string) (Config, error) {
	p := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return Load(p)
}

func TestLoad(t *testing.T) {
	c, err := load(t, "\ufeffPRINTER_IP = 192.168.1.50\r\n# note\r\nPRINTER_SERIAL=22e8\r\nPRINTER_ACCESS_CODE=\"a#b=c\"\r\nHTTP_PORT=9000\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if c.PrinterIP != "192.168.1.50" || c.Serial != "22E8" || c.AccessCode != "a#b=c" || c.HTTPPort != 9000 || c.WebRTCPort != 8555 {
		t.Errorf("%+v", c)
	}
}

func TestLoadErreurs(t *testing.T) {
	_, err := load(t, "PRINTER_IP=imprimante\nHTTP_PORT=99999\n")
	for _, k := range []string{"PRINTER_IP", "PRINTER_SERIAL", "PRINTER_ACCESS_CODE", "HTTP_PORT"} {
		if err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("erreur sur %s attendue : %v", k, err)
		}
	}
}
