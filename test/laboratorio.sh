#!/usr/bin/env bash
# Prende el laboratorio como lo indica el README y comprueba qué pases abren la puerta.
# Uso: test/laboratorio.sh   (API_URL cambia la dirección; COMPOSE_FILE y COMPOSE_PROJECT_NAME, el proyecto)
set -euo pipefail
cd "$(dirname "$0")/.."
api=${API_URL:-http://localhost:8080}
fallos=0
bien() { echo "bien: $1"; }
mal() { echo "MAL: $1"; fallos=$((fallos + 1)); }
esperar() { # segundos, comando
  local n=$1; shift
  for _ in $(seq "$n"); do "$@" >/dev/null 2>&1 && return 0; sleep 1; done
  return 1
}
campo() { python3 -c 'import json,sys; print(json.load(sys.stdin)["data"][sys.argv[1]])' "$1"; }
post() { curl -sS --fail-with-body -X POST -H "Authorization: Bearer ${token:-}" -d "$2" "$api$1"; }
registro() { docker compose logs --no-log-prefix edge; }
aperturas() { registro | grep -c 'unlock pulsed' || true; }
abrio_con() { registro | grep -q "committed $1"; }
abrir() { # la puerta puede tardar en reconectarse
  local antes; antes=$(aperturas)
  post /v1/doors/door_lobby_a/unlock '{}' && sleep 1 && [ "$(aperturas)" -gt "$antes" ]
}
pase() {
  local r; r=$(post /v1/invites '{"site_id":"site_lab","doors":["door_lobby_a"],"zn":["lobby-main"]}')
  jti=$(campo jti <<<"$r"); jws=$(campo fragment_url <<<"$r"); jws=${jws#*#}
}
rechazado() { registro | grep -q "revoked $jti\$"; }
# Que no abra no basta: el equipo pudo estar sordo. Tiene que haberlo leído y rechazado por revocado.
revocado_no_abre() {
  for _ in $(seq 10); do presentar; { rechazado || abrio_con "$jti"; } && break; done
  if abrio_con "$jti"; then mal "abrió un pase revocado: $1"
  elif rechazado; then bien "revocado no abre: $1"
  else mal "el equipo de la puerta no evaluó el pase: $1"; fi
}
# El servidor no puede decir «revocado» si el equipo de la puerta no lo guardó.
sin_confirmar() {
  if post "/v1/invites/$jti/revoke" '{}' >/dev/null 2>&1; then mal "dijo revocado sin confirmación: $1"
  else bien "avisa que la puerta no confirmó la revocación: $1"; fi
}
presentar() { post /v1/lab/present-qr "{\"jws\":\"$jws\"}" >/dev/null || true; sleep 2; }

docker compose up --build -d
esperar 90 curl -fsS "$api/healthz" || { docker compose logs api; echo "MAL: la API no responde"; exit 1; }
token=$(post /v1/auth/login '{"email":"operator@site.local","password":"ChangeMe!23"}' | campo token)
esperar 60 abrir && bien "abrir la puerta" || { docker compose logs edge; mal "abrir la puerta"; exit 1; }

pase; presentar
abrio_con "$jti" && bien "un pase vigente abre" || mal "un pase vigente no abrió"

pase; post "/v1/invites/$jti/revoke" '{}' >/dev/null; sleep 1
docker compose restart edge; esperar 30 abrir || mal "la puerta no volvió tras reiniciar su equipo"
revocado_no_abre "tras reiniciar el equipo de la puerta"

pase; docker compose stop edge
sin_confirmar "con el equipo de la puerta apagado"
docker compose start edge; esperar 30 abrir || mal "la puerta no volvió tras encender su equipo"
revocado_no_abre "revocado con el equipo de la puerta apagado"

# Se revoca con el broker apagado y no se vuelve a revocar: la lista tiene que llegar sola.
pase; docker compose stop emqx
sin_confirmar "con el broker apagado"
docker compose start emqx
esperar 60 abrir && bien "la puerta responde tras reiniciar el broker" || mal "la puerta quedó sorda tras reiniciar el broker"
revocado_no_abre "revocado con el broker apagado"
pase; for _ in $(seq 10); do presentar; abrio_con "$jti" && break; done
abrio_con "$jti" && bien "un pase vigente abre tras reiniciar el broker" || mal "un pase vigente no abrió tras reiniciar el broker"

echo "fallos: $fallos"
[ "$fallos" = 0 ]
