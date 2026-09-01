# Acceso residencial v1.0.0

Producto de software (SaaS) para conserjería y control de acceso en condominios. **El hardware se cotiza aparte.** Nombre interno de trabajo; no es marca registrada.

## Operador (sin ser desarrollador)

Lea **`docs/OPERATOR.md`**. Precio de lista: **`docs/pricing.md`**. Términos / privacidad: `docs/terms.md`, `docs/privacy.md`.

```bat
docker compose up --build -d
```

- Salud: http://localhost:8080/healthz
- Usuario: `operator@site.local` / `ChangeMe!23`
- App Android: `apps/android/portero-resident-debug.apk`

## Coquimbo (cómo vender el primer edificio)

Lea **`docs/coquimbo.md`**. Referentes ButterflyMX / 1VALET / Carson: **`docs/referentes.md`**.

Placa QR del hall: http://localhost:8080/?site=lab (visitante sin app).

Hardware de reja/portón (persona y auto): **`docs/hardware-portones.md`**.

## Qué hace el software
App residente (sesión Bearer): abrir puerta, QR visitante 30 min sin nombre, revocar, directorio opaco. API + borde con ledger `jti` (un uso).

## Qué no incluye
Cerraduras, HID, 2N, cámaras, Play Store, biometría, guardia 24/7.
