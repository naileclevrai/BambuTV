package printer

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"math/big"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/eclipse/paho.mqtt.golang/packets"
)

func apply(t *testing.T, s *state, js string) View {
	t.Helper()
	var m struct {
		Print *report `json:"print"`
	}
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	s.apply(m.Print, time.UnixMilli(1_000_000))
	return s.view()
}

func capture(t *testing.T) string {
	b, err := os.ReadFile("testdata/p2s_pushall.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Capture réelle d'une P2S équipée d'un AMS 2 Pro (projet ha-bambulab).
func TestCaptureP2S(t *testing.T) {
	v := apply(t, newState(), capture(t))
	if v.State != "RUNNING" || v.Percent != 64 || v.Remaining != 62 || v.Layer != 170 || v.Layers != 305 {
		t.Errorf("impression : %+v", v)
	}
	if v.File != "Rear Dry Pod AMS 2 PRO " || v.Speed != "Standard" || v.ETA != 1_000_000+62*60_000 {
		t.Errorf("fichier/vitesse/fin : %q %q %d", v.File, v.Speed, v.ETA)
	}
	if *v.Nozzle != (Temp{254, 255}) || *v.Bed != (Temp{70, 70}) || *v.Chamber != (Temp{47, 0}) {
		t.Errorf("températures : %v %v %v", *v.Nozzle, *v.Bed, *v.Chamber)
	}
	if v.Camera != "disabled" {
		t.Errorf("caméra : %s", v.Camera)
	}
	if len(v.Fans) != 3 || v.Fans[0] != (Fan{"Pièce", 90}) || v.Fans[1].Percent != 0 || v.Fans[2] != (Fan{"Hotend", 100}) {
		t.Errorf("ventilateurs : %+v", v.Fans)
	}
	a := v.AMS[0]
	if *a.Temp != 38.4 || *a.Humidity != 16 || a.Drying || len(a.Slots) != 4 {
		t.Errorf("AMS : %+v", a)
	}
	if s := a.Slots[3]; !s.Active || s.Type != "PETG" || s.Remain != nil || s.Colors[0] != "#FFFFFFFF" {
		t.Errorf("emplacement 4 : %+v", s)
	}
	if s := a.Slots[0]; s.Active || s.Name != "PLA Matte" || *s.Remain != 41 {
		t.Errorf("emplacement 1 : %+v", s)
	}
}

func TestDifferentiel(t *testing.T) {
	s := newState()
	apply(t, s, capture(t))
	v := apply(t, s, `{"print":{"command":"push_status","mc_percent":65,"nozzle_temper":251.5,
		"ams":{"ams":[{"id":"0","dry_time":120,"tray":[{"id":"1"}]}],"tray_exist_bits":"d"}}}`)
	if v.Percent != 65 || v.Layer != 170 || v.Nozzle.Current != 251.5 || v.Nozzle.Target != 255 {
		t.Errorf("fusion : %+v %+v", v, *v.Nozzle)
	}
	a := v.AMS[0]
	if !a.Drying || a.DryMinutes != 120 || a.Slots[0].Type != "PLA" || !a.Slots[1].Empty || a.Slots[2].Empty {
		t.Errorf("AMS : %+v", a)
	}
}

func TestSechageParStatut(t *testing.T) {
	v := apply(t, newState(), `{"print":{"command":"push_status","ams":{"ams":[{"id":"0","info":"1023","dry_time":0}]}}}`)
	if a := v.AMS[0]; !a.Drying || a.DryLabel != "Séchage" {
		t.Errorf("%+v", a)
	}
}

func TestETAStable(t *testing.T) {
	s := newState()
	r := func(m float64, at int64) int64 {
		s.apply(&report{GcodeState: str{"RUNNING", true}, Remaining: num{m, true}}, time.UnixMilli(at))
		return s.view().ETA
	}
	a := r(60, 0)
	if b := r(60, 30_000); a != b {
		t.Errorf("l'heure de fin bouge sans changement : %d %d", a, b)
	}
	if b := r(59, 60_000); a != b {
		t.Errorf("l'heure de fin dérive : %d %d", a, b)
	}
}

func TestAlertes(t *testing.T) {
	s := newState()
	v := apply(t, s, `{"print":{"command":"push_status","print_error":50348032,"hms":[{"attr":50331904,"code":65537},{"attr":50331904,"code":196609}]}}`)
	if len(v.Alerts) != 3 {
		t.Fatalf("%+v", v.Alerts)
	}
	if a := v.Alerts[1]; a.Code != "0300-0100-0001-0001" || a.Severity != "error" || !strings.Contains(a.Text, "plateau") {
		t.Errorf("%+v", a)
	}
	v = apply(t, s, `{"print":{"command":"push_status","print_error":50348044,"hms":[]}}`)
	if len(v.Alerts) != 0 {
		t.Errorf("une annulation n'est pas une erreur : %+v", v.Alerts)
	}
}

func TestMessagesInattendus(t *testing.T) {
	c := New("127.0.0.1", "S", "c")
	for _, p := range []string{``, `[]`, `{}`, `{"print":{}}`, `{"print":null}`,
		`{"print":{"command":"push_status","mc_percent":null,"hms":{},"ams":{"ams":"x","tray_now":""},"gcode_state":3}}`,
		`{"print":{"command":"push_status","ams":{"ams":[{"id":"0","tray":[{"id":"9"},{"id":"-1"},{"id":"0","tray_color":"zz"}]}]}}}`} {
		c.handle([]byte(p))
	}
	c.state.view()
}

func TestAutoritesBambu(t *testing.T) {
	if n := strings.Count(string(bambuCA), "BEGIN CERTIFICATE"); n == 0 {
		t.Fatal("aucun certificat")
	}
	if len(New("1.1.1.1", "S", "c").roots.Subjects()) != strings.Count(string(bambuCA), "BEGIN CERTIFICATE") { //nolint:staticcheck
		t.Error("certificats Bambu mal lus")
	}
}

// broker est une imprimante minimale : TLS, authentification, pushall.
func broker(t *testing.T, serial, code string) (string, *x509.CertPool, chan string) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: serial},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	reqs := make(chan string, 20)
	full := capture(t)
	if f := os.Getenv("BANC_ETAT"); f != "" {
		b, _ := os.ReadFile(f)
		full = string(b)
	}
	serve := func(c net.Conn) {
		defer c.Close()
		for {
			p, err := packets.ReadPacket(c)
			if err != nil {
				return
			}
			switch p := p.(type) {
			case *packets.ConnectPacket:
				a := packets.NewControlPacket(packets.Connack).(*packets.ConnackPacket)
				if p.Username != "bblp" || string(p.Password) != code {
					a.ReturnCode = packets.ErrRefusedNotAuthorised
				}
				a.Write(c)
			case *packets.SubscribePacket:
				a := packets.NewControlPacket(packets.Suback).(*packets.SubackPacket)
				a.MessageID, a.ReturnCodes = p.MessageID, []byte{0}
				a.Write(c)
			case *packets.PingreqPacket:
				packets.NewControlPacket(packets.Pingresp).Write(c)
			case *packets.PublishPacket:
				reqs <- p.TopicName + " " + string(p.Payload)
				out := packets.NewControlPacket(packets.Publish).(*packets.PublishPacket)
				out.TopicName, out.Payload = "device/"+serial+"/report", []byte(full)
				out.Write(c)
				if len(reqs) == 1 && os.Getenv("BANC_PORT") == "" { // première session : coupure volontaire
					time.Sleep(1200 * time.Millisecond) // plus long que minPush
					return
				}
			}
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return ln.Addr().String(), pool, reqs
}

func waitView(t *testing.T, ch <-chan []byte, ok func(View) bool) View {
	t.Helper()
	end := time.After(15 * time.Second)
	for {
		select {
		case b := <-ch:
			var v View
			json.Unmarshal(b, &v)
			if ok(v) {
				return v
			}
		case <-end:
			t.Fatal("état attendu jamais reçu")
		}
	}
}

func start(t *testing.T, addr string, pool *x509.CertPool, serial, code string) <-chan []byte {
	c := New("127.0.0.1", serial, code)
	c.addr, c.roots = "ssl://"+addr, pool
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ch, _ := c.Subscribe()
	go c.Run(ctx)
	return ch
}

func TestConnexionEtReconnexion(t *testing.T) {
	t.Parallel()
	addr, pool, reqs := broker(t, "SERIE1", "secret-code")
	ch := start(t, addr, pool, "SERIE1", "secret-code")
	waitView(t, ch, func(v View) bool { return v.Link == "online" && v.Percent == 64 })
	waitView(t, ch, func(v View) bool { return v.Link == "offline" })
	waitView(t, ch, func(v View) bool { return v.Link == "online" })
	for len(reqs) > 0 {
		r := <-reqs
		if !strings.HasPrefix(r, "device/SERIE1/request ") || !strings.Contains(r, `"command":"pushall"`) {
			t.Errorf("seule la lecture d'état est permise, envoyé : %s", r)
		}
	}
}

func TestMauvaisCode(t *testing.T) {
	t.Parallel()
	addr, pool, _ := broker(t, "SERIE1", "bon")
	waitView(t, start(t, addr, pool, "SERIE1", "mauvais"), func(v View) bool {
		return v.Link == "denied" && strings.Contains(v.LinkText, "Code d'accès")
	})
}

func TestMauvaisNumeroDeSerie(t *testing.T) {
	t.Parallel()
	addr, pool, _ := broker(t, "AUTRE", "bon")
	waitView(t, start(t, addr, pool, "SERIE1", "bon"), func(v View) bool {
		return v.Link == "denied" && strings.Contains(v.LinkText, "série")
	})
}

func TestCertificatInconnu(t *testing.T) {
	t.Parallel()
	addr, _, _ := broker(t, "SERIE1", "bon")
	waitView(t, start(t, addr, x509.NewCertPool(), "SERIE1", "bon"), func(v View) bool {
		return v.Link == "denied" && strings.Contains(v.LinkText, "Certificat")
	})
}
