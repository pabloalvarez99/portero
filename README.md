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

- «No recibió la orden»: no salió nada; vuelve a intentarlo o avisa al conserje.
- «No sabemos si la puerta se abrió»: la orden salió y nadie la confirmó. Mira la puerta y espera 15 segundos antes de repetir.
- «Pase revocado»: el servidor lo avisó. Si el equipo de la puerta está sin conexión, el pase puede abrir hasta que vuelva a conectarse.
- El equipo de la puerta no acepta pases hasta recibir la lista de revocados; abrir desde la app sí funciona.
- Una orden dura 15 segundos. Si la hora del servidor y la del equipo de la puerta difieren en más de eso, la puerta no abre y la app no se entera: deja los dos con hora automática (NTP) y busca «stale command dropped» en `docker compose logs edge`.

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
