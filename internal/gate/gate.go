// Package gate is what the API and the door gateway say to each other over MQTT.
//
// MQTT may deliver a message late, after a network cut, when nobody is watching the
// door, and the broker's confirmation only says that the broker has it. So:
//
//	order:   API sends the order -> gateway asks "still wanted?" -> API says go -> gateway acts and says so
//	revoked: gateway says hello  -> API answers that hello with the list -> gateway saves it and says so
//
// The API only says go while the request is alive, and the gateway only takes a go for
// a question it asked moments ago. No clock has to agree with another.
package gate

import (
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
)

var (
	// ErrNotDone means the gateway was never told to go: it did not act and it will not.
	ErrNotDone = errors.New("el equipo de la puerta no respondió")
	// ErrUnknown means it was told to go and did not say how it ended.
	ErrUnknown = errors.New("el equipo de la puerta no confirmó")
	// ErrFailed means the gateway tried and its controller reported a fault.
	ErrFailed = errors.New("el equipo de la puerta informó una falla")
)

var (
	askWait    = 3 * time.Second // for the gateway to ask "still wanted?"
	resultWait = 5 * time.Second // for it to say how it ended
)

// GoTTL is how long a question of the gateway can be answered. It is shorter than
// resultWait, so when the API gives up nothing will open the door later.
const GoTTL = 3 * time.Second

func Base(site, gateway string) string { return "sites/" + site + "/gateways/" + gateway }

const (
	Commands = "/commands" // API to gateway: Command
	Go       = "/go"       // API to gateway: the nonce of the gateway's question
	Revoked  = "/revoked"  // API to gateway: RevokedList
	Hello    = "/hello"    // gateway to API: a nonce
	Replies  = "/replies"  // gateway to API: Reply
)

type Command struct {
	ID   string `json:"id"`
	Cmd  string `json:"cmd"`
	Door string `json:"door"`
	JWS  string `json:"jws,omitempty"`
}

type Revocation struct {
	JTI string `json:"jti"`
	Exp int64  `json:"exp"`
}

// RevokedList with Hello answers that hello; without it, it is news.
type RevokedList struct {
	ID    string       `json:"id"`
	Hello string       `json:"hello,omitempty"`
	List  []Revocation `json:"list"`
}

type Reply struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // ask, done, failed
	Nonce string `json:"nonce,omitempty"`
}

// Link is the API's side.
type Link struct {
	base string
	// Revoked reads the list of revoked passes when a gateway says hello.
	Revoked func() ([]Revocation, error)

	mu      sync.Mutex
	c       mqtt.Client
	waiting map[string]chan Reply
	listMu  sync.Mutex
}

func NewLink(base string, revoked func() ([]Revocation, error)) *Link {
	return &Link{base: base, Revoked: revoked, waiting: map[string]chan Reply{}}
}

// Listen has to run on every connection: the broker forgets subscriptions.
func (l *Link) Listen(c mqtt.Client) {
	l.mu.Lock()
	l.c = c
	l.mu.Unlock()
	for topic, h := range map[string]mqtt.MessageHandler{Replies: l.onReply, Hello: l.onHello} {
		for c.IsConnectionOpen() {
			tok := c.Subscribe(l.base+topic, 1, h)
			if tok.WaitTimeout(resultWait) && tok.Error() == nil {
				break
			}
			log.Println("subscribe", topic, tok.Error())
			time.Sleep(time.Second)
		}
	}
}

func (l *Link) onReply(_ mqtt.Client, m mqtt.Message) {
	var r Reply
	if json.Unmarshal(m.Payload(), &r) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if ch := l.waiting[r.ID]; ch != nil {
		select {
		case ch <- r:
		default:
		}
	}
}

func (l *Link) onHello(_ mqtt.Client, m mqtt.Message) {
	hello := string(m.Payload())
	go func() {
		if err := l.publishRevoked(uuid.NewString(), hello); err != nil {
			log.Println("revoked list not sent:", err)
		}
	}()
}

// publishRevoked reads and sends under one lock, so the list is never older than the hello.
func (l *Link) publishRevoked(id, hello string) error {
	l.listMu.Lock()
	defer l.listMu.Unlock()
	list, err := l.Revoked()
	if err != nil {
		return err
	}
	return l.publish(Revoked, RevokedList{ID: id, Hello: hello, List: list})
}

func (l *Link) publish(topic string, v any) error {
	l.mu.Lock()
	c := l.c
	l.mu.Unlock()
	return Publish(c, l.base+topic, v)
}

func (l *Link) wait(id string) (chan Reply, func()) {
	ch := make(chan Reply, 4)
	l.mu.Lock()
	l.waiting[id] = ch
	l.mu.Unlock()
	return ch, func() {
		l.mu.Lock()
		delete(l.waiting, id)
		l.mu.Unlock()
	}
}

// Do sends an order and returns nil only when the gateway says that it acted.
func (l *Link) Do(cmd Command) error {
	if l == nil {
		return ErrNotDone
	}
	cmd.ID = uuid.NewString()
	ch, stop := l.wait(cmd.ID)
	defer stop()
	if l.publish(Commands, cmd) != nil {
		return ErrNotDone
	}
	asked := receive(ch, askWait, "ask")
	if asked.Kind != "ask" {
		return ErrNotDone
	}
	if l.publish(Go, asked.Nonce) != nil {
		return ErrNotDone
	}
	switch receive(ch, resultWait, "done", "failed").Kind {
	case "done":
		return nil
	case "failed":
		return ErrFailed
	}
	return ErrUnknown
}

// SendRevoked returns nil only when the gateway says that it saved the list.
func (l *Link) SendRevoked() error {
	if l == nil {
		return ErrUnknown
	}
	id := uuid.NewString()
	ch, stop := l.wait(id)
	defer stop()
	if err := l.publishRevoked(id, ""); err != nil {
		return err
	}
	switch receive(ch, resultWait, "done", "failed").Kind {
	case "done":
		return nil
	case "failed":
		return ErrFailed
	}
	return ErrUnknown
}

// receive skips replies of other kinds, such as the repeats that MQTT may deliver.
func receive(ch chan Reply, wait time.Duration, kinds ...string) Reply {
	end := time.After(wait)
	for {
		select {
		case r := <-ch:
			for _, k := range kinds {
				if r.Kind == k {
					return r
				}
			}
		case <-end:
			return Reply{}
		}
	}
}

// Publish does not wait for the broker: only the other side's answer counts. An
// error means that the message never left.
func Publish(c mqtt.Client, topic string, v any) error {
	// IsConnected is also true while reconnecting; that message would go out later.
	if c == nil || !c.IsConnectionOpen() {
		return ErrNotDone
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	c.Publish(topic, 1, false, b)
	return nil
}
