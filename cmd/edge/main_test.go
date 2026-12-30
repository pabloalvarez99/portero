package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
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

func edge1(t *testing.T, addr, db string, key *ecdsa.PrivateKey, d *door) (stop func()) {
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

// server is the API's side: its link and the passes it has revoked.
type server struct {
	*gate.Link
	c    mqtt.Client
	mu   sync.Mutex
	list []gate.Revocation
	down bool // its database does not answer
}

func (s *server) revoke(jti string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = append(s.list, gate.Revocation{JTI: jti, Exp: time.Now().Add(time.Hour).Unix()})
}

func (s *server) setDown(v bool) { s.mu.Lock(); s.down = v; s.mu.Unlock() }

func api(t *testing.T, addr string, revoked ...string) *server {
	t.Helper()
	s := &server{}
	s.Link = gate.NewLink(base, func() ([]gate.Revocation, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.down {
			return nil, errors.New("down")
		}
		return append([]gate.Revocation{}, s.list...), nil
	})
	for _, j := range revoked {
		s.revoke(j)
	}
	s.c = mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://" + addr).SetClientID("api").
		SetMaxReconnectInterval(200 * time.Millisecond).SetOnConnectHandler(s.Listen))
	if tok := s.c.Connect(); tok.Wait() && tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	t.Cleanup(func() { s.c.Disconnect(0) })
	waitListening()
	return s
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

func order(t *testing.T, s *server, cmd gate.Command) {
	t.Helper()
	cmd.Door = "door_lobby_a"
	if err := s.Do(cmd); err != nil {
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

// waitListening leaves time to subscribe and for its hello to be answered.
func waitListening() { time.Sleep(400 * time.Millisecond) }

func TestRevokedPassStaysRevokedAfterRestart(t *testing.T) {
	addr, db, key, stopBroker := setup(t)
	d := newDoor()
	s := api(t, addr)
	stop := edge1(t, addr, db, key, d)
	waitListening()
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "good")})
	d.wantOpen(t, "a valid pass must work")
	s.revoke("bad")
	if err := s.SendRevoked(); err != nil {
		t.Fatal(err)
	}
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "revoked")

	// Broker and gateway both restart, and this server names no pass: only the gateway's disk remembers.
	stop()
	stopBroker()
	addr2 := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr2)
	s2 := api(t, addr2)
	edge1(t, addr2, db, key, d)
	waitListening()
	order(t, s2, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "revoked before the restart")
	order(t, s2, gate.Command{Cmd: "qr", JWS: pass(t, key, "good-2")})
	d.wantOpen(t, "other passes still work")
}

func TestPassRevokedWhileTheGatewayWasOff(t *testing.T) {
	addr, db, key, _ := setup(t)
	s := api(t, addr, "bad")
	if err := s.SendRevoked(); err == nil {
		t.Fatal("the broker took the list, but no gateway saved it")
	}
	d := newDoor()
	edge1(t, addr, db, key, d)
	waitListening()
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "revoked while the gateway was off")
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "good")})
	d.wantOpen(t, "the list arrived and does not name it")
}

func TestDoorStillAnswersAfterTheBrokerRestarts(t *testing.T) {
	addr, db, key, stopBroker := setup(t)
	d := newDoor()
	edge1(t, addr, db, key, d)
	waitListening()
	stopBroker()
	time.Sleep(100 * time.Millisecond)
	mqtttest.Broker(t, addr)
	time.Sleep(3 * time.Second) // the gateway retries after 1 s, then 2 s
	order(t, api(t, addr), gate.Command{Cmd: "unlock"})
	d.wantOpen(t, "after a broker restart")
}

// An order that waited in a network cut finds nobody asking for it any more.
func TestLateOrderDoesNotOpenTheDoor(t *testing.T) {
	addr, db, key, _ := setup(t)
	d := newDoor()
	s := api(t, addr)
	edge1(t, addr, db, key, d)
	waitListening()
	b, _ := json.Marshal(gate.Command{ID: "old", Cmd: "unlock", Door: "door_lobby_a"})
	s.c.Publish(base+gate.Commands, 1, false, b).Wait()
	d.wantClosed(t, "nobody is waiting for this order")
	order(t, s, gate.Command{Cmd: "unlock"})
	d.wantOpen(t, "a fresh order")
}

func TestLateOrRepeatedGoDoesNotOpenTheDoor(t *testing.T) {
	addr, db, key, _ := setup(t)
	d := newDoor()
	edge1(t, addr, db, key, d)
	c := api(t, addr).c
	nonces := make(chan string, 4)
	c.Subscribe(base+gate.Replies, 1, func(_ mqtt.Client, m mqtt.Message) {
		var r gate.Reply
		if _ = json.Unmarshal(m.Payload(), &r); r.Kind == "ask" {
			nonces <- r.Nonce
		}
	}).Wait()
	waitListening()
	b, _ := json.Marshal(gate.Command{ID: "x", Cmd: "unlock", Door: "door_lobby_a"})
	c.Publish(base+gate.Commands, 1, false, b).Wait()
	first := <-nonces
	time.Sleep(gate.GoTTL + 100*time.Millisecond)
	_ = gate.Publish(c, base+gate.Go, first)
	d.wantClosed(t, "the go came too late")
	c.Publish(base+gate.Commands, 1, false, b).Wait()
	second := <-nonces
	_ = gate.Publish(c, base+gate.Go, second)
	_ = gate.Publish(c, base+gate.Go, second)
	d.wantOpen(t, "a go in time")
	d.wantClosed(t, "the same go delivered twice")
}

func TestNoPassIsReadBeforeTheRevokedList(t *testing.T) {
	addr, db, key, _ := setup(t)
	d := newDoor()
	s := api(t, addr)
	s.setDown(true)
	edge1(t, addr, db, key, d)
	waitListening()
	// A list that is not the answer to this connection's hello, as one kept in the broker.
	b, _ := json.Marshal(gate.RevokedList{ID: "old", Hello: "another", List: []gate.Revocation{}})
	s.c.Publish(base+gate.Revoked, 1, false, b).Wait()
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "maybe-revoked")})
	d.wantClosed(t, "the list has not arrived")
	order(t, s, gate.Command{Cmd: "unlock"})
	d.wantOpen(t, "a resident can still open")
	s.setDown(false)
	time.Sleep(helloWait + 300*time.Millisecond) // it keeps asking
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "maybe-revoked")})
	d.wantOpen(t, "the list arrived and does not name it")
}

func TestRevocationThatIsNotSavedIsNotConfirmed(t *testing.T) {
	addr, db, key, _ := setup(t)
	d := newDoor()
	s := api(t, addr)
	led, err := replay.Open(db, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c := start("tcp://"+addr, "site_lab", "edge-lab-01", &key.PublicKey, 0, led, d)
	t.Cleanup(func() { c.Disconnect(50) })
	waitListening()
	_ = led.Close() // the disk stops answering
	s.revoke("bad")
	if err := s.SendRevoked(); !errors.Is(err, gate.ErrFailed) {
		t.Fatalf("want ErrFailed, got %v", err)
	}
	order(t, s, gate.Command{Cmd: "qr", JWS: pass(t, key, "bad")})
	d.wantClosed(t, "the gateway could not save that it was revoked")
}
