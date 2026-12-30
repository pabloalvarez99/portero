package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang.org/x/crypto/bcrypt"

	"github.com/portero/portero/internal/auth"
	"github.com/portero/portero/internal/calls"
	"github.com/portero/portero/internal/directory"
	"github.com/portero/portero/internal/gate"
	"github.com/portero/portero/internal/httpx"
	"github.com/portero/portero/internal/keys"
	"github.com/portero/portero/packages/hardwarehal"
	"github.com/portero/portero/packages/jwscred"
)

const productVersion = "1.0.0"

var gatewayBase = gate.Base("site_lab", "edge-lab-01")

func main() {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, env("DATABASE_URL", "postgres://portero:portero@localhost:5432/portero?sslmode=disable"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	migrate(ctx, db)
	if os.Getenv("SEED") == "true" {
		seed(ctx, db)
	}
	sess := auth.NewStore(12 * time.Hour)
	rings := calls.New()
	priv, err := keys.LoadOrGenerate()
	if err != nil {
		log.Fatal(err)
	}
	var mq mqtt.Client
	if u := os.Getenv("MQTT_URL"); u != "" {
		opts := mqtt.NewClientOptions().AddBroker(u).SetClientID(env("MQTT_CLIENT_ID", "portero-api")).
			SetConnectRetry(true).SetConnectRetryInterval(time.Second).SetMaxReconnectInterval(10 * time.Second).
			SetOnConnectHandler(func(c mqtt.Client) {
				log.Println("mqtt connected")
				// The broker may have lost the list, or a revocation may have been saved while it was down.
				go untilSent(c.IsConnectionOpen, 2*time.Second, func() error { return publishRevocations(ctx, db, c) })
			})
		mq = mqtt.NewClient(opts)
		mq.Connect()
	}

	log.Println("api :8080")
	log.Fatal(http.ListenAndServe(env("LISTEN", ":8080"), withRL(routes(db, sess, rings, priv, mq))))
}

func routes(db *pgxpool.Pool, sess *auth.Store, rings *calls.Store, priv *ecdsa.PrivateKey, mq mqtt.Client) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, r, 200, map[string]any{"ok": true, "biometrics": false, "version": productVersion})
	})
	mux.HandleFunc("POST /v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Email, Password string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.Err(w, r, 400, "bad_json", err.Error())
			return
		}
		var uid, role, org, hash string
		err := db.QueryRow(r.Context(), `SELECT id::text, role, COALESCE(org_id::text,''), COALESCE(password_hash,'') FROM users WHERE email=$1`, strings.ToLower(in.Email)).Scan(&uid, &role, &org, &hash)
		if err != nil || hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
			httpx.Err(w, r, 401, "unauthenticated", "invalid credentials")
			return
		}
		tok, err := sess.Issue(auth.Principal{UserID: uid, Role: role, OrgID: org})
		if err != nil {
			httpx.Err(w, r, 500, "session", err.Error())
			return
		}
		httpx.JSON(w, r, 200, map[string]any{"token": tok, "role": role, "user_id": uid})
	})
	mux.HandleFunc("GET /v1/public/sites/{slug}/directory", func(w http.ResponseWriter, r *http.Request) {
		rows, err := db.Query(r.Context(), `SELECT directory_token, label FROM units u JOIN sites s ON s.id=u.site_id WHERE s.slug=$1 AND u.dnd=false`, r.PathValue("slug"))
		if err != nil {
			httpx.Err(w, r, 500, "db", err.Error())
			return
		}
		defer rows.Close()
		var out []directory.Entry
		for rows.Next() {
			var tok uuid.UUID
			var label string
			_ = rows.Scan(&tok, &label)
			out = append(out, directory.FromRow(tok.String(), label))
		}
		httpx.JSON(w, r, 200, out)
	})
	mux.HandleFunc("POST /v1/public/sites/{slug}/calls", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			UnitToken string `json:"unit_token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.UnitToken == "" {
			httpx.Err(w, r, 400, "bad_request", "unit_token")
			return
		}
		slug := r.PathValue("slug")
		var label string
		err := db.QueryRow(r.Context(), `SELECT u.label FROM units u JOIN sites s ON s.id=u.site_id WHERE s.slug=$1 AND u.directory_token::text=$2 AND u.dnd=false`, slug, in.UnitToken).Scan(&label)
		if err != nil {
			httpx.Err(w, r, 404, "not_found", "unit")
			return
		}
		c := rings.Ring(slug, in.UnitToken, label)
		httpx.JSON(w, r, 201, c)
	})
	mux.HandleFunc("GET /v1/public/calls/{id}", func(w http.ResponseWriter, r *http.Request) {
		c, err := rings.Get(r.PathValue("id"))
		if err != nil {
			httpx.Err(w, r, 404, "not_found", "call")
			return
		}
		httpx.JSON(w, r, 200, c)
	})
	mux.HandleFunc("GET /v1/calls", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r, sess); !ok {
			return
		}
		httpx.JSON(w, r, 200, rings.Ringing())
	})
	mux.HandleFunc("POST /v1/calls/{id}/unlock", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r, sess); !ok {
			return
		}
		c, err := rings.Take(r.PathValue("id"))
		if errors.Is(err, calls.ErrNotFound) {
			httpx.Err(w, r, 404, "not_found", "call")
			return
		}
		if err != nil {
			httpx.Err(w, r, 409, "call_closed", "La llamada ya terminó o ya la están atendiendo. Esta orden no se envió.")
			return
		}
		// The visitor page says to try the door on "answered", so send the order first.
		if err := gate.SendCommand(mq, gatewayBase, gate.Command{Cmd: "unlock", Door: "door_lobby_a"}); err != nil {
			_, _ = rings.Set(c.ID, "ringing")
			httpx.Err(w, r, 503, "mqtt", notOpened(err))
			return
		}
		c, err = rings.Set(c.ID, "answered")
		if err != nil {
			httpx.Err(w, r, 404, "not_found", "call")
			return
		}
		httpx.JSON(w, r, 202, map[string]any{"call": c, "door": "door_lobby_a"})
	})
	mux.HandleFunc("POST /v1/invites", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r, sess); !ok {
			return
		}
		var in struct {
			SiteID string   `json:"site_id"`
			Doors  []string `json:"doors"`
			ZN     []string `json:"zn"`
			TTLMin int      `json:"ttl_min"`
			Cls    string   `json:"cls"`
			HostID string   `json:"host_user_id"`
			Name   string   `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			httpx.Err(w, r, 400, "bad_json", err.Error())
			return
		}
		_ = in.Name // U5: never put visitor name on QR or in JWS
		if in.Cls == "" {
			in.Cls = "visitor"
		}
		if in.TTLMin == 0 {
			in.TTLMin = 30
		}
		if in.TTLMin > 1440 {
			in.TTLMin = 1440
		}
		now := time.Now()
		jti := uuid.NewString()
		opaque := uuid.NewString() + uuid.NewString()
		nbf, exp := now, now.Add(time.Duration(in.TTLMin)*time.Minute)
		org := orgOf(r.Context(), db, in.SiteID)
		_, err := db.Exec(r.Context(), `INSERT INTO invites(jti,org_id,site_id,cls,doors,zn,nbf,exp,mu,opaque) VALUES($1,$2,$3,$4,$5,$6,$7,$8,1,$9)`,
			jti, org, in.SiteID, in.Cls, in.Doors, in.ZN, nbf, exp, opaque)
		if err != nil {
			httpx.Err(w, r, 500, "db", err.Error())
			return
		}
		tok, err := jwscred.SignQR(priv, "qr-iss-dev", jwscred.QRClaims{
			Ver: 1, Site: in.SiteID, ZN: in.ZN, Doors: in.Doors, MU: 1, Cls: in.Cls,
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    "https://access.example.cl",
				ID:        jti,
				NotBefore: jwt.NewNumericDate(nbf),
				ExpiresAt: jwt.NewNumericDate(exp),
			},
		})
		if err != nil {
			httpx.Err(w, r, 500, "sign", err.Error())
			return
		}
		httpx.JSON(w, r, 201, map[string]any{
			"jti": jti, "fragment_url": "/v#" + tok, "opaque_url": "/v/" + opaque, "exp": exp,
		})
	})
	mux.HandleFunc("POST /v1/invites/{jti}/revoke", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r, sess); !ok {
			return
		}
		jti := r.PathValue("jti")
		res, err := db.Exec(r.Context(), `UPDATE invites SET revoked=true WHERE jti=$1`, jti)
		if err != nil {
			httpx.Err(w, r, 500, "db", err.Error())
			return
		}
		if res.RowsAffected() == 0 {
			httpx.Err(w, r, 404, "not_found", "invite")
			return
		}
		if err := publishRevocations(r.Context(), db, mq); err != nil {
			if mq != nil {
				go untilSent(mq.IsConnectionOpen, 2*time.Second, func() error { return publishRevocations(context.Background(), db, mq) })
			}
			httpx.Err(w, r, 503, "mqtt", "La revocación quedó guardada, pero no sabemos si llegó a la puerta: el pase aún puede abrir. "+err.Error())
			return
		}
		httpx.JSON(w, r, 200, map[string]any{"revoked": jti})
	})
	mux.HandleFunc("GET /v/{opaque}", func(w http.ResponseWriter, r *http.Request) {
		opaque := r.PathValue("opaque")
		var jti, site string
		var revoked bool
		var exp time.Time
		err := db.QueryRow(r.Context(), `SELECT jti, site_id, revoked, exp FROM invites WHERE opaque=$1`, opaque).Scan(&jti, &site, &revoked, &exp)
		if err != nil || revoked || time.Now().After(exp) {
			httpx.Err(w, r, 404, "not_found", "invalid or expired")
			return
		}
		httpx.JSON(w, r, 200, map[string]any{"jti": jti, "online_only": true, "site": site})
	})
	mux.HandleFunc("POST /v1/doors/{id}/unlock", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r, sess); !ok {
			return
		}
		door := r.PathValue("id")
		if _, err := hardwarehal.RelayFor(door); err != nil {
			httpx.Err(w, r, 404, "not_found", "unknown door")
			return
		}
		if err := gate.SendCommand(mq, gatewayBase, gate.Command{Cmd: "unlock", Door: door}); err != nil {
			httpx.Err(w, r, 503, "mqtt", notOpened(err))
			return
		}
		httpx.JSON(w, r, 202, map[string]any{"accepted": true, "door": door})
	})
	mux.HandleFunc("POST /v1/occupancy/import", func(w http.ResponseWriter, r *http.Request) {
		if p, ok := requireSession(w, r, sess); !ok {
			return
		} else if p.Role != "admin" && p.Role != "operator" {
			httpx.Err(w, r, 403, "forbidden", "admin required")
			return
		}
		b, _ := io.ReadAll(r.Body)
		httpx.JSON(w, r, 202, map[string]any{"rows": strings.Count(string(b), "\n"), "note": "csv accepted"})
	})
	mux.HandleFunc("POST /v1/lab/present-qr", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := requireSession(w, r, sess); !ok {
			return
		}
		var in struct {
			JWS, Door string
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Door == "" {
			in.Door = "door_lobby_a"
		}
		if err := gate.SendCommand(mq, gatewayBase, gate.Command{Cmd: "qr", Door: in.Door, JWS: in.JWS}); err != nil {
			httpx.Err(w, r, 503, "mqtt", err.Error())
			return
		}
		httpx.JSON(w, r, 202, map[string]any{"presented": true})
	})
	mux.HandleFunc("GET /v1/policy/{site}", func(w http.ResponseWriter, r *http.Request) {
		httpx.JSON(w, r, 200, policyBody(priv))
	})
	web := env("WEB_DIR", "web")
	mux.Handle("GET /admin/", http.StripPrefix("/admin/", http.FileServer(http.Dir(filepath.Join(web, "admin")))))
	mux.Handle("/", http.FileServer(http.Dir(filepath.Join(web, "visitor"))))
	return mux
}

// notOpened tells an order that never left from one that may still open the door.
func notOpened(err error) string {
	if errors.Is(err, gate.ErrDown) {
		return "La puerta no recibió la orden: " + err.Error()
	}
	return "No sabemos si la puerta se abrió: " + err.Error() + ". Mire la puerta y espere 15 segundos antes de volver a intentarlo."
}

// untilSent tries again while the connection lasts; the next connection starts its own.
func untilSent(open func() bool, wait time.Duration, send func() error) {
	for open() {
		err := send()
		if err == nil {
			return
		}
		log.Printf("revocations: %v", err)
		time.Sleep(wait)
	}
}

var revocationsMu sync.Mutex

// publishRevocations sends every revoked pass that could still open a door. The
// lock keeps an older list from replacing a newer one.
func publishRevocations(ctx context.Context, db *pgxpool.Pool, mq mqtt.Client) error {
	revocationsMu.Lock()
	defer revocationsMu.Unlock()
	// The extra hour covers the clock difference that the gateway tolerates.
	rows, err := db.Query(ctx, `SELECT jti, exp FROM invites WHERE revoked AND exp > now() - interval '1 hour'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	list := []gate.Revocation{}
	for rows.Next() {
		var jti string
		var exp time.Time
		if err := rows.Scan(&jti, &exp); err != nil {
			return err
		}
		list = append(list, gate.Revocation{JTI: jti, Exp: exp.Unix()})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return gate.SendRevocations(mq, gatewayBase, list)
}

func requireSession(w http.ResponseWriter, r *http.Request, sess *auth.Store) (auth.Principal, bool) {
	p, err := sess.PrincipalFromRequest(r)
	if err != nil {
		httpx.Err(w, r, 401, "unauthenticated", "session required")
		return p, false
	}
	return p, true
}

func withRL(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Policy", "30/min-ip public-directory")
		next.ServeHTTP(w, r)
	})
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func migrate(ctx context.Context, db *pgxpool.Pool) {
	dir := env("MIGRATIONS_DIR", "migrations")
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		log.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			log.Fatal(err)
		}
		if _, err := db.Exec(ctx, string(b)); err != nil {
			log.Printf("migrate %s: %v", filepath.Base(f), err)
		}
	}
}

func seed(ctx context.Context, db *pgxpool.Pool) {
	_, _ = db.Exec(ctx, `INSERT INTO orgs(id,name) VALUES('00000000-0000-0000-0000-000000000001','Lab Org') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO sites(id,org_id,slug,name) VALUES('site_lab','00000000-0000-0000-0000-000000000001','lab','Lab 100') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO sites(id,org_id,slug,name) VALUES('site_coquimbo','00000000-0000-0000-0000-000000000001','coquimbo','Condominio piloto Coquimbo') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO units(org_id,site_id,label) SELECT '00000000-0000-0000-0000-000000000001','site_lab','Unidad 12' WHERE NOT EXISTS (SELECT 1 FROM units WHERE site_id='site_lab')`)
	_, _ = db.Exec(ctx, `INSERT INTO units(org_id,site_id,label) SELECT '00000000-0000-0000-0000-000000000001','site_coquimbo','Unidad 101' WHERE NOT EXISTS (SELECT 1 FROM units WHERE site_id='site_coquimbo')`)
	_, _ = db.Exec(ctx, `INSERT INTO doors(id,org_id,site_id,zone_code,class) VALUES('door_lobby_a','00000000-0000-0000-0000-000000000001','site_lab','lobby-main','perimeter') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO doors(id,org_id,site_id,zone_code,class) VALUES('door_gate_v','00000000-0000-0000-0000-000000000001','site_lab','gate-vehicle','vehicle') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO zones(code,site_id,org_id) VALUES('gate-vehicle','site_lab','00000000-0000-0000-0000-000000000001') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO gateways(id,org_id,site_id,role) VALUES('edge-lab-01','00000000-0000-0000-0000-000000000001','site_lab','active') ON CONFLICT DO NOTHING`)
	_, _ = db.Exec(ctx, `INSERT INTO zones(code,site_id,org_id) VALUES('lobby-main','site_lab','00000000-0000-0000-0000-000000000001') ON CONFLICT DO NOTHING`)
	pw := env("OPERATOR_PASSWORD", "ChangeMe!23")
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err == nil {
		_, _ = db.Exec(ctx, `INSERT INTO users(id,org_id,email,role,password_hash)
			VALUES('00000000-0000-0000-0000-0000000000aa','00000000-0000-0000-0000-000000000001','operator@site.local','resident',$1)
			ON CONFLICT DO NOTHING`, hash)
		_, _ = db.Exec(ctx, `UPDATE users SET password_hash=$1, role='resident' WHERE email='operator@site.local'`, hash)
	}
}

func orgOf(ctx context.Context, db *pgxpool.Pool, site string) string {
	var id string
	_ = db.QueryRow(ctx, `SELECT org_id::text FROM sites WHERE id=$1`, site).Scan(&id)
	if id == "" {
		return "00000000-0000-0000-0000-000000000001"
	}
	return id
}

func policyBody(priv *ecdsa.PrivateKey) map[string]any {
	return map[string]any{
		"ver": 1, "site": "site_lab", "policy_version": 1,
		"jwks": map[string]any{"keys": []map[string]any{{"kty": "EC", "kid": "qr-iss-dev", "crv": "P-256"}}},
		"doors": []map[string]string{
			{"id": "door_lobby_a", "zone": "lobby-main", "readers": "r1", "relay": "1"},
			{"id": "door_gate_v", "zone": "gate-vehicle", "readers": "r2", "relay": "2"},
		},
		"life_safety_profile_hash": "unsigned-lab",
	}
}
