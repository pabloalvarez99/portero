# Hardware para abrir reja / portón (persona y vehículo)

El software **nunca mueve el fierro**. Solo cierra un **contacto seco** (como si alguien apretara el botón que ya existe). El motor o la chapa hacen el resto.

Regla: **no fabricamos motor ni chapa.** Usamos lo que el condominio ya tiene, o un kit chileno de electricista.

```
App / placa QR / pase
        ↓
  API + edge (este producto)
        ↓
  Relé 1 s (contacto NA, lado SEGURO, adentro)
        ↓
  ┌─────────────────┴──────────────────┐
  Peatonal                         Vehicular
  chapa 12/24 V                    bornes BOT / PUSH / START
  o abre-portón                    de la central del motor
```

---

## 1. Persona (peatonal)

En Coquimbo casi siempre es **una de estas tres**:

| Qué hay hoy | Qué hacemos | Fallo de luz | Incendio |
|---|---|---|---|
| **Abre-portón / chapa eléctrica** 12 o 24 V (la más común) | Relé da un pulso de ~1 s a la chapa. Sigue el botón del conserje. | **Cerrada** (fail-secure). Hay que tener llave mecánica / palanca. | No es vía de escape típica; si el comité la declara escape, hay que cambiar a maglock fail-open. |
| **Electroimán (maglock)** + botón REX | Relé **corta** o **da** 12/24 V según cómo esté cableado. **No** lo cablea el software: lo cablea el electricista. | Maglock de escape: **se suelta** (fail-open) con fuente listada. | El **panel de incendio** suelta el imán. **Nuestra caja no va en ese circuito.** |
| **Solo candado / cerrojo manual** | No hay piloto hasta poner chapa eléctrica (~CLP 40–120 mil + instalador). | — | — |

**Lista de compra peatonal (piloto 1 puerta):**

- Relé 12/24 V **contacto seco** DIN o módulo industrial (Finder / Songle en zócalo, no un Shelly de casa si el comité es serio). Pulso 0,5–2 s.
- Fuente 12 V 3 A **aparte** de la del motor vehicular.
- UPS chico (500–1000 VA) para **el relé + mini-PC/edge**, no para el motor del auto.
- Pulsador de salida (REX) al lado de adentro: la gente sale sin app.
- Llave / palanca de emergencia (inventario firmado).
- Caja estanca IP65 **adentro** del recinto, no en la calle.
- Opcional lector: QR USB/IP o HID Signo **si** hay presupuesto; el MVP es placa QR + cámara del celular.

No uses un **Shelly/sonoff casero** en un condominio: se quema, no hay bitácora local, y el comité te echa.

---

## 2. Vehículo (portón corredizo o batiente)

En Chile el motor ya está: **Nice, PPA, Garen, Centurion, Rossi, BFT, Veloti**. La placa tiene bornes tipo:

**BOT / PUSH / START / STEP / SbS / KEY / PB** = contacto **NA** (normalmente abierto).  
Eso es exactamente el botón del control remoto o el pulsador de la caseta.

**Qué hacemos:** el mismo tipo de relé, **en paralelo** al pulsador. Un pulso de 1 s = “paso a paso”: abre si está cerrado, detiene si se mueve (según la central). Hay que **probarlo de día** con el auto afuera: algunas centrales interpretan un segundo pulso como STOP.

| Pieza | Para qué | Nota Coquimbo |
|---|---|---|
| Motor que ya existe | Mueve la reja | No lo cambies en el piloto |
| Relé contacto seco | Simula el botón | Cable corto, lado seguro |
| **Fotocélulas** | No aplasta un auto/niño | Si no hay, **no automatizamos cierre**. Solo abrir. |
| Loop / sensor de piso | Auto en el umbral | Opcional; caro |
| Luz naranja / sirena | Norma de portón | Dejarla como está |
| Desbloqueo con llave en el motor | Corte de luz | El conserje debe saber usarla |
| Límite de carrera | No destroza el muro | No lo toques |

**No** conectes 220 V del motor a nuestra Raspberry. Solo los dos hilos del pulsador (seco).

**Barrera tipo plaza de peaje:** mismo truco (contacto de “ticket/open”). Distinto fierro, misma idea.

---

## 3. Dos puertas, un cerebro

En un condominio típico:

| ID en software | Hardware | Pulso |
|---|---|---|
| `door_lobby_a` | Peatonal / hall | Relé 1 |
| `door_gate_v` | Vehicular | Relé 2 |

El edge ya manda `cmd=unlock` + `door=…`. El instalador mapea cada `door` a un relé. **Nunca un solo relé para peatón y auto.**

`door_gate_v` ya existe en seed/policy (relé 2). En lab el mock pulsa; en recinto el electricista cablea BOT/COM al relé 2. **El cable se deja listo el día 1.**

---

## 4. Lo que el electricista debe firmar (checklist)

Antes de conectar el relé:

- [ ] Foto de la **placa del motor** con bornes visibles (BOT/COM).
- [ ] Tensión de la chapa peatonal (12 o 24 V, AC o DC).
- [ ] Hay **salida peatonal** (REX) que no depende de internet.
- [ ] Hay **fotocélulas** en el vehicular, o el relé **solo abre** (no cierra).
- [ ] El circuito de **incendio / maglock de escape** no pasa por nuestra caja.
- [ ] Desbloqueo manual del motor: llave en conserjería.
- [ ] Prueba: app → relé clac → portón se mueve **una vez**; segundo pulso no deja el auto aplastado.
- [ ] Prueba: cortar internet → el control remoto **sigue** abriendo (el motor no depende de nosotros).

---

## 5. Presupuesto de hardware (orden de magnitud, no cotización)

| Ítem | CLP aprox. |
|---|---|
| Relé + zócalo + fuente 12 V (1 puerta) | 25–60 mil |
| Caja + riel DIN + UPS 1 kVA | 80–180 mil |
| Mini PC / NUC edge + LTE USB | 150–400 mil |
| Chapa eléctrica peatonal (si no hay) | 40–120 mil + mano de obra |
| Maglock + fuente fail-safe (si es escape) | 120–350 mil |
| Motor vehicular **nuevo** (solo si no hay) | 250–800 mil kit Nice/PPA + instalación |
| Lector QR/HID (opcional, no MVP) | 150–500 mil |
| Placa QR impresa | 10–20 mil |

**Piloto inteligente:** el edificio **ya tiene** motor y chapa. Tú pones **relé + edge + placa**. Eso cabe en cientos de miles, no en millones.

---

## 6. Lo que no es hardware de portón

- Cámara: sirve para **ver**, no para abrir. ONVIF después.
- Control remoto 433 MHz: que siga existiendo como **plan B**. No lo clones; es inseguro y no es tu producto.
- LPR (patente): no en el primer recinto.
- Cerradura de depto (SALTO): otro proyecto.

---

## 7. Mapeo al software de este repo

| Evento | Hardware |
|---|---|
| `POST /v1/doors/door_lobby_a/unlock` | Relé peatonal 1 s |
| `POST /v1/calls/{id}/unlock` | Igual, hall |
| Pase QR `zn: lobby-main` | Relé peatonal al validar JWS |
| `POST /v1/doors/door_gate_v/unlock` | Relé 2 (BOT/COM del motor) |
| Internet caído | Control remoto + llave; residentes con tarjeta OEM si hay |

El edge pulsa. Si el relé no está, en lab el mock dice `unlock pulsed`. En Coquimbo el electricista cambia el mock por GPIO/OSDP/HID.
