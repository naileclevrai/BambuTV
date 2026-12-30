// Package printer lit la télémétrie de la P2S par MQTT local, en lecture seule.
package printer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/eclipse/paho.mqtt.golang/packets"
)

// Autorités de certification de Bambu Lab, dont « BBL Device CA N7-V2 » (P2S).
//
//go:embed bbl-ca.pem
var bambuCA []byte

var errSerial = errors.New("numéro de série différent")

const minPush = 400 * time.Millisecond // cadence maximale vers les navigateurs

type Client struct {
	addr, serial, code string
	roots              *x509.CertPool

	mu    sync.Mutex
	state *state
	subs  map[chan []byte]struct{}
	last  []byte
	dirty chan struct{}
}

func New(ip, serial, code string) *Client {
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(bambuCA)
	return &Client{
		addr: "ssl://" + ip + ":8883", serial: serial, code: code, roots: pool,
		state: newState(), subs: map[chan []byte]struct{}{}, dirty: make(chan struct{}, 1),
	}
}

// Subscribe renvoie un canal qui contient toujours le dernier état connu.
func (c *Client) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 1)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last, _ = json.Marshal(c.state.view())
	}
	ch <- c.last
	c.subs[ch] = struct{}{}
	return ch, func() {
		c.mu.Lock()
		delete(c.subs, ch)
		c.mu.Unlock()
	}
}

func (c *Client) publishLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.dirty:
		}
		c.mu.Lock()
		b, _ := json.Marshal(c.state.view())
		if string(b) != string(c.last) {
			c.last = b
			for ch := range c.subs {
				select { // un client lent ne garde que le dernier état
				case <-ch:
				default:
				}
				ch <- b
			}
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(minPush):
		}
	}
}

func (c *Client) markDirty() {
	select {
	case c.dirty <- struct{}{}:
	default:
	}
}

func (c *Client) setLink(link, text string) {
	c.mu.Lock()
	c.state.Link, c.state.LinkText = link, text
	c.mu.Unlock()
	c.markDirty()
}

// tlsConfig vérifie que le certificat vient de Bambu Lab et porte le numéro de
// série attendu : le code d'accès n'est jamais envoyé à une autre machine.
func (c *Client) tlsConfig() *tls.Config {
	return &tls.Config{
		// Le firmware P2S 01.02.00.00 ne répond pas à un ClientHello TLS 1.3.
		MaxVersion: tls.VersionTLS12,
		MinVersion: tls.VersionTLS12,
		// Le certificat ne contient pas l'adresse IP ; VerifyConnection remplace
		// le contrôle standard par la chaîne Bambu et le numéro de série.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			inter := x509.NewCertPool()
			for _, cert := range cs.PeerCertificates[1:] {
				inter.AddCert(cert)
			}
			leaf := cs.PeerCertificates[0]
			_, err := leaf.Verify(x509.VerifyOptions{
				Roots: c.roots, Intermediates: inter,
				KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
			})
			if err != nil {
				return fmt.Errorf("certificat de l'imprimante refusé : %w", err)
			}
			if !strings.EqualFold(leaf.Subject.CommonName, c.serial) {
				return errSerial
			}
			return nil
		},
	}
}

// Run maintient la connexion jusqu'à l'annulation de ctx.
func (c *Client) Run(ctx context.Context) {
	go c.publishLoop(ctx)
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := c.session(ctx)
		if ctx.Err() != nil {
			return
		}
		link, text := describe(err)
		slog.Warn("imprimante déconnectée", "raison", text, "erreur", err)
		c.setLink(link, text)
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		if link == "denied" {
			backoff = 30 * time.Second // ne pas marteler l'imprimante avec un mauvais code
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func describe(err error) (link, text string) {
	switch {
	case errors.Is(err, packets.ErrorRefusedBadUsernameOrPassword), errors.Is(err, packets.ErrorRefusedNotAuthorised):
		return "denied", "Code d'accès refusé par l'imprimante"
	case errors.Is(err, errSerial) || strings.Contains(err.Error(), errSerial.Error()):
		return "denied", "Le numéro de série ne correspond pas à cette imprimante"
	case strings.Contains(err.Error(), "certificat de l'imprimante refusé"):
		return "denied", "Certificat de l'imprimante non reconnu"
	}
	return "offline", "Imprimante hors ligne, reconnexion…"
}

func (c *Client) session(ctx context.Context) error {
	lost := make(chan error, 1)
	report := "device/" + c.serial + "/report"

	o := mqtt.NewClientOptions().
		AddBroker(c.addr).
		SetClientID(fmt.Sprintf("bambu-tv-%08x", rand.Uint32())).
		SetUsername("bblp").SetPassword(c.code).
		SetTLSConfig(c.tlsConfig()).
		SetProtocolVersion(4).
		SetConnectTimeout(10 * time.Second).
		SetKeepAlive(20 * time.Second).SetPingTimeout(10 * time.Second).
		SetAutoReconnect(false).
		SetConnectionLostHandler(func(_ mqtt.Client, err error) { lost <- err })
	m := mqtt.NewClient(o)
	if t := m.Connect(); t.Wait() && t.Error() != nil {
		return t.Error()
	}
	defer m.Disconnect(100)

	first := make(chan struct{}, 1)
	t := m.Subscribe(report, 0, func(_ mqtt.Client, msg mqtt.Message) {
		if c.handle(msg.Payload()) {
			select {
			case first <- struct{}{}:
			default:
			}
		}
	})
	if !t.WaitTimeout(10*time.Second) || t.Error() != nil {
		return fmt.Errorf("abonnement MQTT impossible : %v", t.Error())
	}

	// Seul message émis : une demande de lecture de l'état complet.
	pushall := func() {
		m.Publish("device/"+c.serial+"/request", 0, false,
			`{"pushing":{"sequence_id":"0","command":"pushall","version":1,"push_target":1}}`)
	}
	pushall()

	noData := time.NewTimer(20 * time.Second)
	defer noData.Stop()
	resync := time.NewTicker(10 * time.Minute)
	defer resync.Stop()
	online := false
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-lost:
			return fmt.Errorf("connexion perdue : %w", err)
		case <-first:
			if !online {
				online = true
				noData.Stop()
				slog.Info("télémétrie reçue")
				c.setLink("online", "")
			}
		case <-noData.C:
			if !online {
				return errors.New("aucune donnée reçue")
			}
		case <-resync.C:
			pushall()
		}
	}
}

func (c *Client) handle(payload []byte) bool {
	var msg struct {
		Print *report `json:"print"`
	}
	if err := json.Unmarshal(payload, &msg); err != nil {
		slog.Debug("message MQTT ignoré", "erreur", err)
		return false
	}
	if msg.Print == nil || msg.Print.Command.v != "push_status" {
		return false
	}
	c.mu.Lock()
	c.state.apply(msg.Print, time.Now())
	c.mu.Unlock()
	c.markDirty()
	return true
}
