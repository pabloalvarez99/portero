package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"log"
	"os"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/portero/portero/internal/gate"
	"github.com/portero/portero/internal/keys"
	"github.com/portero/portero/internal/replay"
	"github.com/portero/portero/packages/hardwarehal"
	"github.com/portero/portero/packages/jwscred"
)

func main() {
	ttl, _ := time.ParseDuration(env("PENDING_TTL", "8s"))
	skew, _ := time.ParseDuration(env("CLOCK_SKEW", "120s"))
	led, err := replay.Open(env("JTI_DB", "/tmp/jti.db"), ttl)
	if err != nil {
		log.Fatal(err)
	}
	var priv *ecdsa.PrivateKey
	for i := 0; i < 60; i++ {
		priv, err = keys.Load()
		if err == nil && priv != nil {
			break
		}
		time.Sleep(time.Second)
	}
	if priv == nil {
		log.Fatal("waiting for KEY_PATH from api")
	}
	pub := keys.Public(priv)
	drv := &hardwarehal.Mock{PulseOK: true, ContactOpen: true, ContactFaulted: false}
	if os.Getenv("CONTACT_FAULTED") == "1" {
		drv.ContactFaulted = true
		drv.ContactOpen = false
	}
	if os.Getenv("NO_OPEN") == "1" {
		drv.ContactOpen = false
	}

	start(env("MQTT_URL", "tcp://localhost:1883"), env("SITE_ID", "site_lab"), env("MQTT_CLIENT_ID", "edge-lab-01"), pub, skew, led, drv)
	log.Println("edge authorizer active")
	select {}
}

type question struct {
	cmd gate.Command
	at  time.Time
}

type edge struct {
	base string
	pub  *ecdsa.PublicKey
	skew time.Duration
	led  *replay.Ledger
	drv  hardwarehal.AccessHardwareDriver

	mu sync.Mutex
	// The hello of this connection, and whether its list arrived. Without it a pass revoked
	// while this gateway was off would still open, so passes are refused; orders still work.
	hello  string
	listed bool
	asked  map[string]question

	reading sync.Mutex // one pass at a time
}

func start(broker, site, id string, pub *ecdsa.PublicKey, skew time.Duration, led *replay.Ledger, drv hardwarehal.AccessHardwareDriver) mqtt.Client {
	e := &edge{base: gate.Base(site, id), pub: pub, skew: skew, led: led, drv: drv, asked: map[string]question{}}
	opts := mqtt.NewClientOptions().AddBroker(broker).SetClientID(id).
		SetConnectRetry(true).SetConnectRetryInterval(time.Second).SetMaxReconnectInterval(10 * time.Second).
		// The broker forgets subscriptions when the connection drops, so subscribe on every
		// connection.
		SetOnConnectHandler(func(c mqtt.Client) {
			hello := uuid.NewString()
			e.mu.Lock()
			e.hello, e.listed = hello, false
			e.mu.Unlock()
			for topic, h := range map[string]mqtt.MessageHandler{gate.Revoked: e.onRevoked, gate.Commands: e.onCommand, gate.Go: e.onGo} {
				for c.IsConnectionOpen() {
					tok := c.Subscribe(e.base+topic, 1, h)
					if tok.WaitTimeout(5*time.Second) && tok.Error() == nil {
						break
					}
					log.Println("subscribe", topic, tok.Error())
					time.Sleep(time.Second)
				}
			}
			log.Println("edge listening")
			e.askForList(c, hello)
		})
	cli := mqtt.NewClient(opts)
	cli.Connect()
	return cli
}

// askForList says hello until the list of this connection is on disk.
func (e *edge) askForList(c mqtt.Client, hello string) {
	for c.IsConnectionOpen() {
		e.mu.Lock()
		over := e.listed || e.hello != hello
		e.mu.Unlock()
		if over {
			return
		}
		c.Publish(e.base+gate.Hello, 1, false, hello)
		time.Sleep(helloWait)
	}
}

var helloWait = 2 * time.Second

func (e *edge) reply(c mqtt.Client, r gate.Reply) {
	if err := gate.Publish(c, e.base+gate.Replies, r); err != nil {
		log.Println("reply not sent", r.Kind, err)
	}
}

func (e *edge) onRevoked(c mqtt.Client, m mqtt.Message) {
	var l gate.RevokedList
	if err := json.Unmarshal(m.Payload(), &l); err != nil {
		log.Println("revocations not read:", err)
		return
	}
	if err := e.led.Revoke(context.Background(), l.List); err != nil {
		log.Println("revocations not saved:", err)
		e.mu.Lock()
		again := e.listed
		hello := e.hello
		e.listed = false
		e.mu.Unlock()
		if again { // otherwise it is still asking
			go e.askForList(c, hello)
		}
		e.reply(c, gate.Reply{ID: l.ID, Kind: "failed"})
		return
	}
	// A list that waited in the broker is worth saving, but only the answer to this
	// connection's hello names everything revoked while this gateway was off.
	e.mu.Lock()
	if l.Hello != "" && l.Hello == e.hello {
		e.listed = true
	}
	e.mu.Unlock()
	log.Println("revocations saved", len(l.List))
	e.reply(c, gate.Reply{ID: l.ID, Kind: "done"})
}

func (e *edge) onCommand(c mqtt.Client, m mqtt.Message) {
	var cmd gate.Command
	if err := json.Unmarshal(m.Payload(), &cmd); err != nil {
		log.Println("command", err)
		return
	}
	nonce := uuid.NewString()
	e.mu.Lock()
	for n, q := range e.asked {
		if time.Since(q.at) > gate.GoTTL {
			delete(e.asked, n)
		}
	}
	e.asked[nonce] = question{cmd, time.Now()}
	e.mu.Unlock()
	e.reply(c, gate.Reply{ID: cmd.ID, Kind: "ask", Nonce: nonce})
}

func (e *edge) onGo(c mqtt.Client, m mqtt.Message) {
	var nonce string
	if err := json.Unmarshal(m.Payload(), &nonce); err != nil {
		log.Println("go", err)
		return
	}
	e.mu.Lock()
	q, ok := e.asked[nonce]
	delete(e.asked, nonce)
	listed := e.listed
	e.mu.Unlock()
	if !ok || time.Since(q.at) > gate.GoTTL {
		log.Println("late go dropped")
		return
	}
	ctx := context.Background()
	switch q.cmd.Cmd {
	case "unlock":
		// Apart, so that a slow controller does not hold up the other messages.
		go func() {
			if err := e.drv.Unlock(ctx, q.cmd.Door, 3*time.Second); err != nil {
				log.Println("unlock", err)
				e.reply(c, gate.Reply{ID: q.cmd.ID, Kind: "failed"})
				return
			}
			relay, _ := hardwarehal.RelayFor(q.cmd.Door)
			log.Println("unlock pulsed", q.cmd.Door, "relay", relay)
			e.reply(c, gate.Reply{ID: q.cmd.ID, Kind: "done"})
		}()
	case "qr":
		e.reply(c, gate.Reply{ID: q.cmd.ID, Kind: "done"}) // read; the log says what it decided
		if !listed {
			log.Println("pass refused: the list of revoked passes has not arrived")
			return
		}
		go func() {
			e.reading.Lock()
			defer e.reading.Unlock()
			handleQR(ctx, q.cmd.JWS, q.cmd.Door, e.pub, e.skew, e.led, e.drv)
		}()
	}
}

func handleQR(ctx context.Context, tok, door string, pub *ecdsa.PublicKey, skew time.Duration, led *replay.Ledger, drv hardwarehal.AccessHardwareDriver) {
	c, err := jwscred.ParseQR(tok, func(*jwt.Token) (any, error) { return pub, nil }, skew, time.Now())
	if err != nil {
		log.Println("qr verify", err)
		return
	}
	if revoked, err := led.Revoked(ctx, c.ID); err != nil {
		log.Println("revocations not read, pass refused:", err)
		return
	} else if revoked {
		log.Println("revoked", c.ID)
		return
	}
	okDoor := false
	for _, d := range c.Doors {
		if d == door {
			okDoor = true
		}
	}
	if !okDoor {
		log.Println("door bind fail")
		return
	}
	st, _ := drv.State(ctx, door)
	if err := led.Tentative(ctx, c.ID, c.MU, st.ContactFaulted); err != nil {
		log.Println("jti", err)
		return
	}
	if err := drv.Unlock(ctx, door, 3*time.Second); err != nil {
		_ = led.Rollback(ctx, c.ID)
		log.Println("pulse fail rollback")
		return
	}
	st, _ = drv.State(ctx, door)
	switch {
	case st.ContactFaulted:
		time.Sleep(2 * time.Second)
		_ = led.Commit(ctx, c.ID)
		log.Println("consume_without_contact", c.ID)
	case st.ContactOpen:
		_ = led.Commit(ctx, c.ID)
		log.Println("committed", c.ID)
	default:
		time.Sleep(led.PendingTTL)
		st2, _ := drv.State(ctx, door)
		if st2.ContactOpen {
			_ = led.Commit(ctx, c.ID)
			log.Println("committed late", c.ID)
		} else {
			_ = led.Rollback(ctx, c.ID)
			log.Println("rollback pending_ttl", c.ID)
		}
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
