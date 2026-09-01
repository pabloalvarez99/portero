# App Android residente (lab)

Kotlin + Jetpack Compose. Habla con el API en `http://10.0.2.2:8080` (emulador).

## Qué hace
- Comprueba `/healthz` (biometrics off)
- **Abrir puerta** → `POST /v1/doors/door_lobby_a/unlock` (lab `X-Dev-Unlock`)
- **QR visitante** 30 min, `typ: portero-qr+jwt`, **sin nombre**
- **Revocar pase**
- **Directorio** opaco (sin nombres/emails)

## Compilar
API + edge deben estar arriba: `docker compose up -d` en la raíz del repo.

```bat
set JAVA_HOME=C:\Program Files\Eclipse Adoptium\jdk-21.0.12.101-hotspot
set ANDROID_HOME=%USERPROFILE%\Android\Sdk
gradlew.bat :app:assembleDebug
```

APK: `app/build/outputs/apk/debug/app-debug.apk`

Teléfono físico: cambia `API_BASE` en `app/build.gradle.kts` a `http://IP-DE-TU-PC:8080`.
