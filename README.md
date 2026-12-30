# Empieza aquí — Acceso de condominio (laboratorio)

**No está en producción.** Esto corre en un PC de prueba. No hay edificios reales de Coquimbo en la nube. No hay Play Store. Versión de software: 1.0.0.

Manual largo, en español, para comité / residente / visitante / electricista: **[`docs/EMPIEZA-AQUI.md`](docs/EMPIEZA-AQUI.md)**.

---

## Camino numerado (1 al 10)

1. **Qué es:** timbre inteligente. El visitante usa la **placa** QR (web, sin app), llama; el **residente** abre en el celular. Un **relé** hace clic. El **conserje** no se despide. El **incendio** no lo apaga esta app.
2. **Quién:** **comité** (paga), **residente** (app), **visitante** (placa o **pase** de 30 min, sin su nombre), **electricista** (cables).
3. **Prender:** Docker Desktop → en esta carpeta `docker compose up --build -d`.
4. **¿Está vivo?** http://localhost:8080/healthz → `"ok": true`, `"biometrics": false` (**healthz**).
5. **Entrar (laboratorio):** **`operator@site.local`** / `ChangeMe!23` — admin http://localhost:8080/admin/ — placa http://localhost:8080/?site=lab
6. **Dos QR:** **placa** = llamar (no es llave). **Pase** = QR temporal que sí puede abrir.
7. **Peatonal:** chapa 12/24 V + relé. **Vehicular:** bornes **BOT** / **PUSH** del motor (Nice, PPA, etc.) + relé. Sin **fotocélulas**, el auto **solo abre**, no cierra. Detalle: `docs/hardware-portones.md`.
8. **Coquimbo:** un edificio, **piloto 30 días**, un portón. `docs/coquimbo.md`.
9. **Precio de lista:** **CLP 2.900** / departamento / mes (mín. 20) + CLP 250.000 puesta en marcha. Hardware aparte. `docs/pricing.md`.
10. **Siguiente:** permiso del comité por escrito. No más pantallas en el emulador hasta que un portón real tenga placa.

**Comprobar que funciona:** `test/laboratorio.sh` prende todo, crea pases, los revoca y verifica qué abre la puerta. Lo que dice la app y lo que falta saber:

- «El equipo de la puerta confirmó la apertura»: el equipo recibió la orden y activó la cerradura. No mide si alguien pasó.
- «La puerta no se abrió»: el equipo no respondió. Esa orden ya no abrirá más tarde; se puede repetir.
- «No sabemos si la puerta se abrió»: el equipo recibió la orden y no dijo cómo terminó, o se cortó la conexión. Mira la puerta antes de repetir.
- «Pase revocado»: el equipo de la puerta lo guardó en su disco. Si no lo confirma, la app avisa que el pase aún puede abrir y el servidor lo sigue enviando.
- Al conectarse, el equipo pide la lista de revocados y no acepta pases hasta recibirla; abrir desde la app sí funciona.
- Las órdenes no dependen de la hora de los equipos. El vencimiento de los pases sí: deja el servidor y el equipo de la puerta con hora automática (NTP).

---

## Glosario de una línea

| Palabra | Significado |
|---|---|
| compose | Receta Docker que prende API, base de datos y borde |
| healthz | Página que dice si el servidor está vivo |
| relé | Interruptor que imita el botón del conserje |
| placa | Cartel QR fijo en el hall |
| pase | QR de visita que caduca |
| SaaS | Software de suscripción; **no** incluye el fierro del portón |

Sitio público (cara comercial — **no abre portones**): fuera de línea desde noviembre de 2026; estaba en `acceso-residencial-one.vercel.app`.

Código: https://github.com/pabloalvarez99/portero
