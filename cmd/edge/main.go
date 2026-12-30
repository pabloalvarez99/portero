package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"log"
	"os"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/golang-jwt/jwt/v5"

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

func start(broker, site, id string, pub *ecdsa.PublicKey, skew time.Duration, led *replay.Ledger, drv hardwarehal.AccessHardwareDriver) mqtt.Client {
	base := gate.Base(site, id)
	// Whether the list of revoked passes arrived on this connection. Without it a pass revoked
	// while this gateway was off would still open, so passes are refused; orders still work.
	var listed atomic.Bool
	onRevocations := func(_ mqtt.Client, m mqtt.Message) {
		var list []gate.Revocation
		if err := json.Unmarshal(m.Payload(), &list); err != nil {
			listed.Store(false)
			log.Println("revocations not read, passes refused:", err)
			return
		}
		if err := led.Revoke(context.Background(), list); err != nil {
			listed.Store(false)
			log.Println("revocations not saved, passes refused:", err)
			return
		}
		listed.Store(true)
		log.Println("revocations saved", len(list))
	}
	onCommand := func(_ mqtt.Client, m mqtt.Message) {
		var cmd gate.Command
		if err := json.Unmarshal(m.Payload(), &cmd); err != nil {
			log.Println("command", err)
			return
		}
		if cmd.Stale(time.Now()) {
			log.Printf("stale command dropped %s %s: sent %d ms ago by the server's clock; if every order is dropped, set both clocks", cmd.Cmd, cmd.Door, time.Now().UnixMilli()-cmd.SentAt)
			return
		}
		ctx := context.Background()
		switch cmd.Cmd {
		case "unlock":
			if err := drv.Unlock(ctx, cmd.Door, 3*time.Second); err != nil {
				log.Println("unlock", err)
				return
			}
			relay, _ := hardwarehal.RelayFor(cmd.Door)
			log.Println("unlock pulsed", cmd.Door, "relay", relay)
		case "qr":
			if !listed.Load() {
				log.Println("pass refused: the list of revoked passes has not arrived")
				return
			}
			handleQR(ctx, cmd.JWS, cmd.Door, pub, skew, led, drv)
		}
	}
	opts := mqtt.NewClientOptions().AddBroker(broker).SetClientID(id).
		SetConnectRetry(true).SetConnectRetryInterval(time.Second).SetMaxReconnectInterval(10 * time.Second).
		// The broker forgets subscriptions when the connection drops, so subscribe on every
		// connection.
		SetOnConnectHandler(func(c mqtt.Client) {
			listed.Store(false)
			for _, s := range []struct {
				topic string
				h     mqtt.MessageHandler
			}{{base + "/revocations", onRevocations}, {base + "/commands", onCommand}} {
				if tok := c.Subscribe(s.topic, 1, s.h); tok.Wait() && tok.Error() != nil {
					log.Println("subscribe", s.topic, tok.Error())
					return
				}
			}
			log.Println("edge listening")
		})
	cli := mqtt.NewClient(opts)
	cli.Connect()
	return cli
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
