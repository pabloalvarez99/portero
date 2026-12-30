package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/golang-jwt/jwt/v5"

	"github.com/portero/portero/internal/gate"
	"github.com/portero/portero/internal/mqtttest"
	"github.com/portero/portero/internal/replay"
	"github.com/portero/portero/packages/hardwarehal"
	"github.com/portero/portero/packages/jwscred"
)

var base = gate.Base("site_lab", "edge-lab-01")

type door struct {
	hardwarehal.Mock
	opened chan string
}

func (d *door) Unlock(_ context.Context, id string, _ time.Duration) error {
	d.opened <- id
	return nil
}

func (d *door) wantOpen(t *testing.T, why string) {
	t.Helper()
	select {
	case <-d.opened:
	case <-time.After(5 * time.Second):
		t.Fatalf("the door did not open: %s", why)
	}
}

func (d *door) wantClosed(t *testing.T, why string) {
	t.Helper()
	select {
	case <-d.opened:
		t.Fatalf("the door opened: %s", why)
	case <-time.After(700 * time.Millisecond):
	}
}

func newDoor() *door {
	return &door{Mock: hardwarehal.Mock{PulseOK: true, ContactOpen: true}, opened: make(chan string, 8)}
}

func edge(t *testing.T, addr, db string, key *ecdsa.PrivateKey, d *door) (stop func()) {
	t.Helper()
	led, err := replay.Open(db, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c := start("tcp://"+addr, "site_lab", "edge-lab-01", &key.PublicKey, 0, led, d)
	stop = func() { c.Disconnect(50); _ = led.Close() }
	t.Cleanup(stop)
	return stop
}

func api(t *testing.T, addr string) mqtt.Client {
	t.Helper()
	c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://" + addr).SetClientID("api").
		SetMaxReconnectInterval(200 * time.Millisecond))
	if tok := c.Connect(); tok.Wait() && tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	t.Cleanup(func() { c.Disconnect(0) })
	return c
}

func pass(t *testing.T, key *ecdsa.PrivateKey, jti string) string {
	t.Helper()
	tok, err := jwscred.SignQR(key, "k", jwscred.QRClaims{Doors: []string{"door_lobby_a"}, RegisteredClaims: jwt.RegisteredClaims{
		ID: jti, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

// order sends a command the way the API does.
func order(t *testing.T, c mqtt.Client, cmd gate.Command) {
	t.Helper()
	cmd.Door = "door_lobby_a"
	if err := gate.SendCommand(c, base, cmd); err != nil {
		t.Fatal(err)
	}
}

// list sends the revoked passes, none by default, as the API does on connecting.
func list(t *testing.T, c mqtt.Client, jtis ...string) {
	t.Helper()
	l := []gate.Revocation{}
	for _, j := range jtis {
		l = append(l, gate.Revocation{JTI: j, Exp: time.Now().Add(time.Hour).Unix()})
	}
	if err := gate.SendRevocations(c, base, l); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (addr, db string, key *ecdsa.PrivateKey, stopBroker func()) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	addr = mqtttest.FreeAddr(t)
	return addr, filepath.Join(t.TempDir(), "jti.db"), key, mqtttest.Broker(t, addr)
}

func waitListening() { time.Sleep(400 * time.Millisecond) }

func TestRevokedPassStaysRevokedAfterRestart(t *testing.T) {
	addr, db, key, stopBroker := setup(t)
	d := newDoor()
	stop := edge(t, addr, db, key, d)
	waitListening()
	c := api(t, addr)
	list(t, c)
	order(t, c, gate.Command{Cmd: "qr", JWS: pass(t, key, "good")})
	d.wantOpen(t, "a valid pass must work")
	if err := gate.SendRevocations(c, base, []gate.Revocation{{JTI: "bad", Exp: time.Now().Add(time.Hour).Unix()}}); err != nil {
		t.Fatal(err)
	}
	order(t, c, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "revoked")

	// Broker and gateway both restart, so only the gateway's own disk remembers.
	stop()
	stopBroker()
	addr2 := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr2)
	edge(t, addr2, db, key, d)
	waitListening()
	c2 := api(t, addr2)
	list(t, c2)
	order(t, c2, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "revoked before the restart")
	order(t, c2, gate.Command{Cmd: "qr", JWS: pass(t, key, "good-2")})
	d.wantOpen(t, "other passes still work")
}

func TestPassRevokedWhileTheGatewayWasOff(t *testing.T) {
	addr, db, key, _ := setup(t)
	c := api(t, addr)
	if err := gate.SendRevocations(c, base, []gate.Revocation{{JTI: "bad", Exp: time.Now().Add(time.Hour).Unix()}}); err != nil {
		t.Fatal(err)
	}
	d := newDoor()
	edge(t, addr, db, key, d)
	waitListening()
	order(t, c, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "revoked while the gateway was off")
}

func TestDoorStillAnswersAfterTheBrokerRestarts(t *testing.T) {
	addr, db, key, stopBroker := setup(t)
	d := newDoor()
	edge(t, addr, db, key, d)
	waitListening()
	stopBroker()
	time.Sleep(100 * time.Millisecond)
	mqtttest.Broker(t, addr)
	time.Sleep(3 * time.Second) // the gateway retries after 1 s, then 2 s
	order(t, api(t, addr), gate.Command{Cmd: "unlock"})
	d.wantOpen(t, "after a broker restart")
}

func TestLateOrderDoesNotOpenTheDoor(t *testing.T) {
	addr, db, key, _ := setup(t)
	d := newDoor()
	edge(t, addr, db, key, d)
	waitListening()
	c := api(t, addr)
	b, _ := json.Marshal(gate.Command{Cmd: "unlock", Door: "door_lobby_a", TTL: 15, SentAt: time.Now().Add(-16 * time.Second).UnixMilli()})
	c.Publish(base+"/commands", 1, false, b).Wait()
	d.wantClosed(t, "the order was 16 s old")
	order(t, c, gate.Command{Cmd: "unlock"})
	d.wantOpen(t, "a fresh order")
}

// A broker that lost its list cannot say which passes were revoked while the gateway was off.
func TestNoPassIsReadBeforeTheRevokedList(t *testing.T) {
	addr, db, key, _ := setup(t)
	d := newDoor()
	edge(t, addr, db, key, d)
	waitListening()
	c := api(t, addr)
	order(t, c, gate.Command{Cmd: "qr", JWS: pass(t, key, "maybe-revoked")})
	d.wantClosed(t, "the list has not arrived")
	order(t, c, gate.Command{Cmd: "unlock"})
	d.wantOpen(t, "a resident can still open")
	list(t, c, "other")
	order(t, c, gate.Command{Cmd: "qr", JWS: pass(t, key, "maybe-revoked")})
	d.wantOpen(t, "the list arrived and does not name it")
}

func TestOrderFromAClockFarAheadIsDropped(t *testing.T) {
	if !(gate.Command{TTL: 15, SentAt: time.Now().Add(time.Hour).UnixMilli()}).Stale(time.Now()) {
		t.Fatal("an order dated an hour ahead cannot be told from a late one")
	}
}
