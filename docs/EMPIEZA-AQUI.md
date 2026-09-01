# Empieza aquí (como si tuvieras 10 años, y como si fuéramos una empresa grande)

Este es el **manual número 1**. Si te pierdes, vuelve a este archivo.  
No necesitas haber hablado con nadie antes. No necesitas ser programador.

---

## 1. Qué es este producto (y qué no es)

Imagina un **castillo** (el condominio). Hay una **reja para personas** y una **reja para autos**.  
Hoy un conserje corre a abrir. Nosotros vendemos un **timbre inteligente**:

1. El visitante **escanea un cartel con un dibujo de cuadritos (placa QR)** en el hall.
2. En el celular se abre una **página web**. No instala ninguna app.
3. Busca el departamento (ejemplo: “Unidad 12”). **Llama**.
4. El residente, en **su app**, ve la visita y aprieta **Abrir puerta**.
5. Un **interruptor eléctrico (relé)** hace “clic” un segundo, como el botón del conserje.
6. La reja se abre. Queda **anotado quién abrió**.

También el residente puede mandar un **pase de visita** (otro QR, de 30 minutos). Eso **no** es la placa del hall.

### Esto NO es

- **No está en producción.** Corre en un computador de prueba (laboratorio). Ningún edificio de Coquimbo lo usa todavía como servicio oficial en la nube de Chile.
- Sitio web público (solo vitrina): https://acceso-residencial-one.vercel.app — **no mueve rejas**. Las rejas las mueve el API + relé en el recinto.
- No es Play Store todavía (la app se instala a mano en el piloto).
- No es gastos comunes, no es ComunidadFeliz, no es una cámara mágica, no es reconocimiento de caras.
- **No es un guardia.** El software no pelea, no apaga un incendio, no llama a la ambulancia.

---

## 2. Quién usa qué (cuatro personas)

| Quién | Qué hace | Qué NO hace |
|---|---|---|
| **Comité** | Decide comprar, firma el permiso, paga. Lee este manual y el precio. | No programa. No cablea 220 V. |
| **Residente** | App: entrar, abrir, pase visita, revocar, atender visita en el hall. | No toca el motor del portón. |
| **Visitante** | Escanea la **placa** o muestra el **pase**. Web, sin app. | No ve nombres ni teléfonos en el directorio. |
| **Electricista** | Conecta el **relé** al botón que ya existe. Foto de bornes. | No cambia el programa. No toca el circuito de incendio. |

El **conserje** se queda en su puesto. No lo eches. El producto es para que **corra menos al hall**, no para despedirlo.

---

## 3. Cómo encender el software (primera vez, numerado)

Hace falta Docker Desktop abierto en el PC.

1. Abre una carpeta llamada `portero` (donde está este proyecto).
2. Escribe: `docker compose up --build -d`  
   (**compose** = receta que prende varios programitas juntos: base de datos, API, borde.)
3. Espera un minuto.
4. Abre en el navegador: http://localhost:8080/healthz  
   Eso se llama **healthz**: es el “¿estás vivo?”. Debe decir `"ok": true` y `"biometrics": false` (sin caras).
5. Visitante (placa): http://localhost:8080/?site=lab
6. Administración: http://localhost:8080/admin/
7. Usuario de laboratorio: **`operator@site.local`**  
   Contraseña de laboratorio: **`ChangeMe!23`**  
   (Cámbiala antes de un edificio real.)

Si healthz no abre: Docker no está prendido, o el puerto 8080 está ocupado. Eso **no** es producción; es tu PC.

---

## 4. Dos QR distintos (muy importante)

| Nombre | Para qué | ¿Abre solo? |
|---|---|---|
| **Placa** (cartel fijo en la pared) | El visitante entra a la web, busca unidad, **llama**. Como ButterflyMX. | No. El residente (o el conserje) autoriza. |
| **Pase** (QR de 30 min en el celular) | El residente lo mandó. El visitante lo muestra al lector. | Sí, si no está vencido ni revocado. **Sin nombre** de la visita. |

Si mezclas placa y pase, alguien fotografía el cartel y cree que es una llave para siempre. **No lo es.**

---

## 5. Hardware: personas vs autos (palabras simples)

El programa **no empuja el fierro**. Solo cierra un **relé** (interruptor) un segundo.

### Peatonal (personas, a pie)

- Casi siempre hay una **chapa eléctrica** 12 o 24 voltios.
- El relé le da un toque: se abre y se cierra.
- Siempre un botón **adentro** para salir sin celular.
- Siempre una **llave** si se corta la luz.

### Vehicular (autos)

- El motor ya está (marcas en Chile: Nice, PPA, Garen, Centurion, Veloti…).
- En la cajita del motor busca cables **BOT** o **PUSH** o **START** (el mismo del botón de la caseta).
- El relé se conecta **ahí**, en paralelo. **No** conectes 220 V a la computadora.
- Si no hay **fotocélulas** (ojitos que ven si hay un auto), el piloto **solo abre**, no cierra. Un portón que aplasta un auto es un juicio.

Dos puertas = **dos relés**. Nunca uno solo para peatón y auto.

**El incendio no pasa por la app.** Si hay imán de emergencia, lo suelta el panel de bomberos, no nuestro clic.

Detalle para el electricista: `docs/hardware-portones.md`.

---

## 6. Primer edificio en Coquimbo (30 días)

1. Elige **un** condominio con portón **ya eléctrico**.
2. Habla 8 minutos con el **comité** (no con el conserje).
3. Contrato de **piloto 30 días** a nombre de la **comunidad**.
4. Electricista: foto de la placa del motor + relé adentro.
5. Pegas la **placa** QR.
6. Cinco residentes prueban la app.
7. El conserje **sigue**.
8. A los 30 días: ¿abrieron de verdad? Si no, retiras la placa.

Plan largo: `docs/coquimbo.md`.

---

## 7. Precio de lista (software)

- **CLP 2.900** por departamento al mes (mínimo 20 departamentos).
- Puesta en marcha: **CLP 250.000** una vez.
- Cerraduras, motor, cables: **los vende el electricista**, no van en este precio.
- IVA extra.

Más: `docs/pricing.md`. Términos y privacidad: `docs/terms.md`, `docs/privacy.md`.

---

## 8. Advertencias de empresa grande (no las saltes)

- **No está en producción.** Laboratorio. Sin nube Chile, sin Play Store, sin SOC2, sin 10.000 empleados.
- **No despidas al conserje** por este software.
- **La salida de incendio no es la app.**
- Biometría (caras) **apagada**.
- El visitante **no** lleva su nombre en el QR.
- El directorio público solo dice cosas como **“Unidad 12”**, no “Juan Pérez” ni teléfonos.

---

## 9. Si eres del comité: carta corta

*“Probamos 30 días un timbre con QR en un acceso. El visitante llama; el residente abre en el celular. El conserje no se elimina. Si no sirve, se retira. Precio piloto según lista 2.900/dpto/mes + instalación.”*

---

## 10. Mapa del resto de papeles

| Archivo | Para quién |
|---|---|
| Este (`EMPIEZA-AQUI.md`) | Todos |
| `docs/OPERATOR.md` | Quien prende Docker |
| `docs/coquimbo.md` | Ventas en terreno |
| `docs/hardware-portones.md` | Electricista |
| `docs/referentes.md` | Producto (ButterflyMX, etc.) |
| `docs/pricing.md` | Precio |
| App Android | `apps/android/` |
