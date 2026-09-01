package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"log"
	"os"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/golang-jwt/jwt/v5"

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

	opts := mqtt.NewClientOptions().AddBroker(env("MQTT_URL", "tcp://localhost:1883")).SetClientID(env("MQTT_CLIENT_ID", "edge-lab-01"))
	cli := mqtt.NewClient(opts)
	for i := 0; i < 30; i++ {
		if tok := cli.Connect(); tok.Wait() && tok.Error() == nil {
			break
		} else {
			log.Printf("mqtt wait: %v", tok.Error())
			time.Sleep(time.Second)
		}
	}
	base := "sites/" + env("SITE_ID", "site_lab") + "/gateways/" + env("MQTT_CLIENT_ID", "edge-lab-01")
	revoked := map[string]bool{}
	cli.Subscribe(base+"/revocations", 1, func(_ mqtt.Client, m mqtt.Message) {
		revoked[string(m.Payload())] = true
	})
	cli.Subscribe(base+"/commands", 1, func(_ mqtt.Client, m mqtt.Message) {
		var cmd struct {
			Cmd, Door, JWS string
		}
		_ = json.Unmarshal(m.Payload(), &cmd)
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
			handleQR(ctx, cmd.JWS, cmd.Door, pub, skew, led, drv, revoked)
		}
	})
	log.Println("edge authorizer active")
	select {}
}

func handleQR(ctx context.Context, tok, door string, pub *ecdsa.PublicKey, skew time.Duration, led *replay.Ledger, drv *hardwarehal.Mock, revoked map[string]bool) {
	c, err := jwscred.ParseQR(tok, func(*jwt.Token) (any, error) { return pub, nil }, skew, time.Now())
	if err != nil {
		log.Println("qr verify", err)
		return
	}
	if revoked[c.ID] {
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


