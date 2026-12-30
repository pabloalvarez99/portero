package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/portero/portero/internal/auth"
	"github.com/portero/portero/internal/calls"
	"github.com/portero/portero/internal/gate"
	"github.com/portero/portero/internal/keys"
	"github.com/portero/portero/internal/mqtttest"
)

type lab struct {
	url, token string
	rings      *calls.Store
}

func (l lab) post(t *testing.T, path, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", l.url+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+l.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (l lab) invite(t *testing.T) string {
	t.Helper()
	code, body := l.post(t, "/v1/invites", `{"site_id":"site_lab","doors":["door_lobby_a"],"zn":["lobby-main"]}`)
	var j struct{ Data struct{ JTI string } }
	if err := json.Unmarshal([]byte(body), &j); code != 201 || err != nil || j.Data.JTI == "" {
		t.Fatalf("invite: %d %s", code, body)
	}
	return j.Data.JTI
}

func newLab(t *testing.T, mq mqtt.Client) lab {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL is required in CI")
		}
		t.Skip("set TEST_DATABASE_URL to run the API tests")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	t.Setenv("MIGRATIONS_DIR", "../../migrations")
	migrate(ctx, db)
	seed(ctx, db)
	t.Setenv("KEY_PATH", t.TempDir()+"/k.pem")
	priv, err := keys.LoadOrGenerate()
	if err != nil {
		t.Fatal(err)
	}
	sess := auth.NewStore(time.Hour)
	tok, _ := sess.Issue(auth.Principal{Role: "resident"})
	rings := calls.New()
	srv := httptest.NewServer(routes(db, sess, rings, priv, mq))
	t.Cleanup(srv.Close)
	return lab{srv.URL, tok, rings}
}

func client(t *testing.T, addr, id string) mqtt.Client {
	t.Helper()
	c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://" + addr).SetClientID(id))
	if tok := c.Connect(); tok.Wait() && tok.Error() != nil {
		t.Fatal(tok.Error())
	}
	t.Cleanup(func() { c.Disconnect(0) })
	return c
}

func TestRevokeIsNotReportedWhenTheDoorCannotHearIt(t *testing.T) {
	l := newLab(t, nil)
	if code, body := l.post(t, "/v1/invites/"+l.invite(t)+"/revoke", "{}"); code != 503 {
		t.Fatalf("no broker: want 503, got %d %s", code, body)
	}
}

func TestRevokeUnknownPass(t *testing.T) {
	addr := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr)
	l := newLab(t, client(t, addr, "api"))
	if code, body := l.post(t, "/v1/invites/does-not-exist/revoke", "{}"); code != 404 {
		t.Fatalf("want 404, got %d %s", code, body)
	}
}

// The gateway was off when the pass was revoked: it must learn about it on connecting.
func TestRevocationWaitsForTheGateway(t *testing.T) {
	addr := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr)
	l := newLab(t, client(t, addr, "api"))
	a, b := l.invite(t), l.invite(t)
	for _, jti := range []string{a, b} {
		if code, body := l.post(t, "/v1/invites/"+jti+"/revoke", "{}"); code != 200 {
			t.Fatalf("revoke: %d %s", code, body)
		}
	}
	got := make(chan string, 8)
	client(t, addr, "late-edge").Subscribe("sites/site_lab/gateways/edge-lab-01/revocations", 1, func(_ mqtt.Client, m mqtt.Message) {
		got <- string(m.Payload())
	})
	select {
	case p := <-got:
		if !strings.Contains(p, a) || !strings.Contains(p, b) {
			t.Fatalf("both passes must be listed: %s", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the gateway never learned about the revoked passes")
	}
}

func TestVisitorIsNotToldTheDoorOpenedWhenItDidNot(t *testing.T) {
	l := newLab(t, nil)
	c := l.rings.Ring("lab", "tok", "Unidad 12")
	if code, body := l.post(t, "/v1/calls/"+c.ID+"/unlock", "{}"); code != 503 {
		t.Fatalf("no broker: want 503, got %d %s", code, body)
	}
	if got, _ := l.rings.Get(c.ID); got.Status != "ringing" {
		t.Fatalf("visitor page would say the door is open: %s", got.Status)
	}
}

func TestFinishedCallDoesNotOpenTheDoor(t *testing.T) {
	addr := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr)
	l := newLab(t, client(t, addr, "api"))
	c := l.rings.Ring("lab", "tok", "Unidad 12")
	if code, body := l.post(t, "/v1/calls/"+c.ID+"/unlock", "{}"); code != 202 {
		t.Fatalf("live call: %d %s", code, body)
	}
	for _, st := range []string{"expired", "answered", "declined"} {
		_, _ = l.rings.Set(c.ID, st)
		if code, body := l.post(t, "/v1/calls/"+c.ID+"/unlock", "{}"); code != 409 {
			t.Fatalf("%s call: want 409, got %d %s", st, code, body)
		}
	}
}

// silent accepts a message and never confirms it, as a network cut halfway does.
type silent struct {
	mqtt.Client
	sent atomic.Int32
}

func (s *silent) IsConnectionOpen() bool { return true }
func (s *silent) Publish(string, byte, bool, any) mqtt.Token {
	s.sent.Add(1)
	return unconfirmed{}
}

type unconfirmed struct{ mqtt.Token }

func (unconfirmed) WaitTimeout(d time.Duration) bool { time.Sleep(d / 10); return false }

func TestUnconfirmedOrderIsNotReportedAsNotReceived(t *testing.T) {
	l := newLab(t, &silent{})
	code, body := l.post(t, "/v1/doors/door_lobby_a/unlock", "{}")
	if code != 503 || strings.Contains(body, "no recibió") || !strings.Contains(body, "No sabemos si la puerta se abrió") {
		t.Fatalf("the order may still arrive: %d %s", code, body)
	}
}

func TestTwoResidentsAtOnceOpenOnce(t *testing.T) {
	mq := &silent{}
	l := newLab(t, mq)
	c := l.rings.Ring("lab", "tok", "Unidad 12")
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); l.post(t, "/v1/calls/"+c.ID+"/unlock", "{}") }()
	}
	wg.Wait()
	if n := mq.sent.Load(); n != 1 {
		t.Fatalf("one visit sent %d orders", n)
	}
	if got, _ := l.rings.Get(c.ID); got.Status != "ringing" {
		t.Fatalf("nobody knows that the door opened: %s", got.Status)
	}
}

func TestRevokedListIsSentAgainUntilItArrives(t *testing.T) {
	n := 0
	untilSent(func() bool { return n < 10 }, time.Millisecond, func() error {
		if n++; n < 3 {
			return gate.ErrUnknown
		}
		return nil
	})
	if n != 3 {
		t.Fatalf("tried %d times, want 3", n)
	}
}
