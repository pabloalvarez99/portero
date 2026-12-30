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

// newLab starts the API; mq is its connection to the broker, or nil when it has none.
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
	var link *gate.Link
	if mq != nil {
		link = gate.NewLink(gatewayBase, func() ([]gate.Revocation, error) { return revoked(ctx, db) })
		link.Listen(mq)
	}
	srv := httptest.NewServer(routes(db, sess, rings, priv, link))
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

// gateway answers like the door gateway, up to where the test cuts it.
type gateway struct {
	asks, acts bool
	kind       string // how the order ended
	opened     atomic.Int32
	lists      chan gate.RevokedList
}

func (g *gateway) run(t *testing.T, addr string) {
	t.Helper()
	g.lists = make(chan gate.RevokedList, 32)
	c := client(t, addr, "edge")
	var last atomic.Value
	on := func(topic string, f func(b []byte)) {
		c.Subscribe(gatewayBase+topic, 1, func(_ mqtt.Client, m mqtt.Message) { f(m.Payload()) }).Wait()
	}
	on(gate.Commands, func(b []byte) {
		var cmd gate.Command
		_ = json.Unmarshal(b, &cmd)
		last.Store(cmd.ID)
		if g.asks {
			_ = gate.Publish(c, gatewayBase+gate.Replies, gate.Reply{ID: cmd.ID, Kind: "ask", Nonce: "n"})
		}
	})
	on(gate.Go, func([]byte) {
		g.opened.Add(1)
		if g.acts {
			_ = gate.Publish(c, gatewayBase+gate.Replies, gate.Reply{ID: last.Load().(string), Kind: g.kind})
		}
	})
	on(gate.Revoked, func(b []byte) {
		var l gate.RevokedList
		_ = json.Unmarshal(b, &l)
		g.lists <- l
		if g.acts {
			_ = gate.Publish(c, gatewayBase+gate.Replies, gate.Reply{ID: l.ID, Kind: g.kind})
		}
	})
}

func labWith(t *testing.T, g *gateway) lab {
	t.Helper()
	addr := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr)
	if g != nil {
		g.run(t, addr)
	}
	return newLab(t, client(t, addr, "api"))
}

func TestRevokeSaysSoOnlyWhenTheGatewaySavedIt(t *testing.T) {
	for name, c := range map[string]struct {
		g    *gateway
		want int
	}{
		"saved":       {&gateway{acts: true, kind: "done"}, 200},
		"not saved":   {&gateway{acts: true, kind: "failed"}, 503},
		"no answer":   {&gateway{}, 503},
		"gateway off": {nil, 503},
	} {
		t.Run(name, func(t *testing.T) {
			l := labWith(t, c.g)
			if code, body := l.post(t, "/v1/invites/"+l.invite(t)+"/revoke", "{}"); code != c.want {
				t.Fatalf("want %d, got %d %s", c.want, code, body)
			}
		})
	}
}

func TestHelloIsAnsweredWithEveryRevokedPass(t *testing.T) {
	addr := mqtttest.FreeAddr(t)
	mqtttest.Broker(t, addr)
	l := newLab(t, client(t, addr, "api"))
	a, b := l.invite(t), l.invite(t)
	for _, jti := range []string{a, b} {
		l.post(t, "/v1/invites/"+jti+"/revoke", "{}") // the gateway is off
	}
	g := &gateway{acts: true, kind: "done"}
	g.run(t, addr)
	client(t, addr, "edge-hello").Publish(gatewayBase+gate.Hello, 1, false, "h1").Wait()
	for end := time.After(3 * time.Second); ; {
		select {
		case got := <-g.lists:
			if got.Hello != "h1" {
				continue
			}
			if s, _ := json.Marshal(got.List); !strings.Contains(string(s), a) || !strings.Contains(string(s), b) {
				t.Fatalf("both passes must be listed: %s", s)
			}
			return
		case <-end:
			t.Fatal("the hello was not answered")
		}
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

func TestCallFollowsWhatTheGatewayAnswered(t *testing.T) {
	for name, c := range map[string]struct {
		g      *gateway
		code   int
		says   string
		status string
		orders int32
	}{
		"opened":          {&gateway{asks: true, acts: true, kind: "done"}, 200, "", "answered", 1},
		"gateway off":     {nil, 503, "La puerta no se abrió", "ringing", 0},
		"gateway deaf":    {&gateway{}, 503, "La puerta no se abrió", "ringing", 0},
		"answer lost":     {&gateway{asks: true}, 503, "No sabemos si la puerta se abrió", "unknown", 1},
		"controller fail": {&gateway{asks: true, acts: true, kind: "failed"}, 503, "No sabemos si la puerta se abrió", "unknown", 1},
	} {
		t.Run(name, func(t *testing.T) {
			l := labWith(t, c.g)
			call := l.rings.Ring("lab", "tok", "Unidad 12")
			code, body := l.post(t, "/v1/calls/"+call.ID+"/unlock", "{}")
			if code != c.code || !strings.Contains(body, c.says) {
				t.Fatalf("got %d %s", code, body)
			}
			if got, _ := l.rings.Get(call.ID); got.Status != c.status {
				t.Fatalf("the visitor would read %q, want %q", got.Status, c.status)
			}
			if c.status != "ringing" { // nobody else may open for the same visit
				if code, body := l.post(t, "/v1/calls/"+call.ID+"/unlock", "{}"); code != 409 {
					t.Fatalf("again: want 409, got %d %s", code, body)
				}
			}
			if c.g != nil && c.g.opened.Load() != c.orders {
				t.Fatalf("one visit gave %d orders, want %d", c.g.opened.Load(), c.orders)
			}
		})
	}
}

func TestTwoResidentsAtOnceOpenOnce(t *testing.T) {
	g := &gateway{asks: true, acts: true, kind: "done"}
	l := labWith(t, g)
	c := l.rings.Ring("lab", "tok", "Unidad 12")
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); l.post(t, "/v1/calls/"+c.ID+"/unlock", "{}") }()
	}
	wg.Wait()
	if n := g.opened.Load(); n != 1 {
		t.Fatalf("one visit gave %d orders", n)
	}
}

func TestRevokedListIsSentAgainUntilItIsSaved(t *testing.T) {
	n := 0
	untilSaved(time.Millisecond, func() error {
		if n++; n < 3 {
			return gate.ErrUnknown
		}
		return nil
	})
	if n != 3 {
		t.Fatalf("tried %d times, want 3", n)
	}
}
