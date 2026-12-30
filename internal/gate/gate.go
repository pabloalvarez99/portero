// Package gate is what the API and the door gateway say to each other over MQTT.
package gate

import (
	"encoding/json"
	"errors"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// ErrDown means the message did not reach the broker, so no door will act on it.
var ErrDown = errors.New("sin conexión con la puerta")

func Base(site, gateway string) string { return "sites/" + site + "/gateways/" + gateway }

// Command is an order for now. MQTT may deliver it late, after a network cut,
// when nobody is watching the door; the gateway then has to drop it.
type Command struct {
	Cmd    string `json:"cmd"`
	Door   string `json:"door"`
	JWS    string `json:"jws,omitempty"`
	TTL    int    `json:"ttl_s"`
	SentAt int64  `json:"sent_at_ms"`
}

func (c Command) Stale(now time.Time) bool {
	return now.UnixMilli()-c.SentAt > int64(c.TTL)*1000
}

// Revocation travels in one retained list, so a gateway that was off gets it on connecting.
type Revocation struct {
	JTI string `json:"jti"`
	Exp int64  `json:"exp"`
}

func SendCommand(c mqtt.Client, base string, cmd Command) error {
	cmd.TTL, cmd.SentAt = 15, time.Now().UnixMilli()
	return send(c, base+"/commands", false, cmd)
}

func SendRevocations(c mqtt.Client, base string, list []Revocation) error {
	return send(c, base+"/revocations", true, list)
}

func send(c mqtt.Client, topic string, retained bool, v any) error {
	// IsConnected is also true while reconnecting; that message would go out later.
	if c == nil || !c.IsConnectionOpen() {
		return ErrDown
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tok := c.Publish(topic, 1, retained, b)
	if !tok.WaitTimeout(5 * time.Second) {
		return ErrDown
	}
	return tok.Error()
}
