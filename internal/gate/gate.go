// Package gate is what the API and the door gateway say to each other over MQTT.
package gate

import (
	"encoding/json"
	"errors"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

var (
	// ErrDown means the message never left, so no door will act on it.
	ErrDown = errors.New("sin conexión con la puerta")
	// ErrUnknown means it left and nobody confirmed it: the door may still act on it.
	ErrUnknown = errors.New("nadie confirmó el mensaje")
)

// ackWait is how long the broker has to confirm a message.
var ackWait = 5 * time.Second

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

// Stale is also true for an order from the future: with the clocks that far apart,
// nothing tells a fresh order from one that waited in a network cut.
func (c Command) Stale(now time.Time) bool {
	age, ttl := now.UnixMilli()-c.SentAt, int64(c.TTL)*1000
	return age > ttl || age < -ttl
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
	if !tok.WaitTimeout(ackWait) || tok.Error() != nil {
		return ErrUnknown
	}
	return nil
}
