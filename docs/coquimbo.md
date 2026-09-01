# Arranque real: Coquimbo / La Serena

No empezamos fabricando intercom ni compitiendo con ComunidadFeliz en gastos comunes.  
**Ofrecemos la capa que duele en la puerta:** visitas, QR, abrir desde el celular, bitácora. El administrador sigue usando su software (ComunidadFeliz / EDIFITO / Excel).

## Por qué Coquimbo primero

- Mercado local: se visita el recinto, se habla con el comité, se instala de día.
- Condominios de 40–150 dptos. (Peñuelas, La Serena, Tongoy, Guayacán): un portón peatonal + un vehicular es el caso típico.
- El conserje cuesta caro 24/7; el comité entiende “placa QR + app” mejor que “sistema operativo del edificio”.
- No hay que esperar Santiago ni región AWS Chile.

## Qué vendemos en el piloto (90 días)

Inspiración **ButterflyMX QR plaque** (barato de instalar) + **Kisi** (permisos/logs) + **Carson** (humano solo para excepciones, no día 1).

| Incluido | No incluido (aún) |
|---|---|
| Placa QR en el hall (impreso, laminado, atornillado) | Pantalla táctil 2N/Akuvox cara |
| App residente: abrir, pase visita 30 min, revocar | Facial / LPR |
| Web visitante sin app: buscar unidad → llamar | Centro 24/7 propio |
| Apertura remota + bitácora | Gastos comunes, reservas, pagos |
| 1 controlador comercial + 1–2 puertas | Ascensor, patente, Verkada |

**Precio piloto Coquimbo (lista, IVA extra):**  
- Software: **CLP 2.900 / dpto / mes**, mínimo 20 dptos, 3 meses prepagados.  
- Puesta en marcha: **CLP 250.000** (alta de residentes CSV, placa, 1 hora con el comité).  
- Hardware: cotización del electricista local (HID/2N o lock que ya exista + relé). Si el edificio ya tiene portón eléctrico, el piloto puede ser **solo placa + software + relé**.

## Cómo conseguir el primer recinto

1. Lista de 15 condominios (comité o administrador). Fuente: letreros en portón, Facebook “Condominios Coquimbo”, administradoras locales.
2. Pitch de 8 minutos al **comité**, no al conserje: “el visitante escanea, llama, usted abre; el conserje no corre al hall a cada delivery”.
3. Oferta: **30 días en 1 acceso peatonal**, sin reemplazar al conserje. Si no sirve, se retira la placa.
4. Contrato con la **comunidad** (RUT del condominio), no con un residente suelto. Ley 21.442: el comité autoriza sistemas de acceso.
5. No vender “edificio sin conserje”. Vender **menos filas en la puerta** y **registro de quién abrió**. Carson se ofrece después, con un socio de vigilancia OS10, no como operación propia (Ley 21.659).

## Instalación mínima (día 1 en terreno)

1. Foto del portón, tipo de chapa (eléctrica / maglock / abre-portón).
2. Relé en lado seguro + UPS chico. **El incendio no pasa por nuestra app.** Hardware detallado: [`hardware-portones.md`](hardware-portones.md) (peatonal vs vehicular, bornes BOT/PUSH, fotocélulas).
3. Placa QR `https://i.example.cl/s/SLUG` (en piloto: `http://IP-LAN:8080/?site=SLUG`).
4. CSV de unidades (número / torre). **Sin nombres** en el directorio público si el reglamento no lo permite.
5. 5 residentes beta con la APK sideload. El resto entra cuando Play Store esté.

## Orden de producto (no saltar)

1. **Ahora:** placa + directorio + llamada + abrir + QR visita (este repo).  
2. **Edificio 2:** WhatsApp del pase, package room, portón vehicular.  
3. **Después:** intercom WebRTC de verdad, socio de conserjería remota, PMS.  
4. **Nunca primero:** facial, 1VALET-completo, fabricar hardware.

## Competencia local

ComunidadFeliz ya vende acceso/citofonía a +7.000 comunidades. **No los reemplazamos:** nos integramos (CSV hoy, API si aparece). El diferenciador Coquimbo es **soporte en terreno el mismo día** y placa QR que no exige app al visitante.
