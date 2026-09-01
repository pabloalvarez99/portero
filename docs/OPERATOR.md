# Guía de operación (sin programar)

**Producto:** Acceso residencial v1.0.0 (nombre de trabajo interno; no es marca registrada).

## Qué se vende
- **Software (SaaS):** aplicación Android para residentes, API, consola web de visitantes, motor de pases QR y bitácora.
- **No incluido:** cerraduras, lectores HID, intercomunicador 2N, cámaras, instalación eléctrica, UPS, panel de incendio. Eso lo cotiza el instalador.

## Arranque en un PC con Docker
1. Instale Docker Desktop y ábralo.
2. En la carpeta del producto ejecute: `docker compose up --build -d`
3. Espere ~1 minuto. Compruebe: abra http://localhost:8080/healthz — debe decir `"ok": true` y `"biometrics": false`.
4. Usuario inicial: `operator@site.local` / `ChangeMe!23` (cámbielo en el archivo `compose.yaml`, variable `OPERATOR_PASSWORD`).
5. Instale el APK Android `apps/android/portero-resident-debug.apk` (emulador: API en `10.0.2.2:8080`; teléfono: IP de este PC).
6. En la app: Entrar → Abrir puerta / Pase QR / Revocar / Directorio.

## Precio de lista (software)
Ver `docs/pricing.md`. Hardware e instalación van en una cotización aparte.

## Legal
- Términos: `docs/terms.md`
- Privacidad: `docs/privacy.md` (Ley 19.628 / 21.719; biometría desactivada).
