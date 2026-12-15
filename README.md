# miprojlas2-ble-control

Control completo del proyector Xiaomi MiProjLAS2 por Bluetooth desde Home
Assistant. Fusiona dos proyectos previos (mantenidos aparte, sin cambios,
por si hace falta volver atrás):

- `github.com/davogr80/xiaomi-projector-ble-ha` → carpeta `hogp/`
- `github.com/davogr80/projector-usb` → carpeta `wake-esp32/`

Importados con `git subtree`: el historial completo de cada uno sigue
disponible aquí (`git log -- hogp/...` o `-- wake-esp32/...`).

## Reparto de responsabilidades

| Función | Quién | Carpeta |
|---|---|---|
| **Encender** (wake) | ESP32 XIAO-C3, por Wi-Fi/HTTP, emite el anuncio BLE junto al proyector | `wake-esp32/` |
| Mando completo (power toggle, menú, flechas, OK, volver...) | HOGP daemon en la Pi (BLE), tal cual estaba | `hogp/` |
| Apagar | Mismo daemon de `hogp/`, vía ADB (`script.proyector_apagar`) | `hogp/` |
| Recuperación de vínculo perdido (`auto_rebond`) | `hogp/` | `hogp/` |
| Fallback último recurso (encendido/apagado) | Smart socket, en HA, fuera de este repo | — |

**Por qué el wake va por la ESP32 y no por el daemon de la Pi:** el daemon
de `hogp/` ya mantiene un vínculo BLE emparejado con el proyector (bond
real, con claves). Anunciarse además como "MI RC" (identidad del mando)
desde ese mismo adaptador generaría conflicto. La ESP32 hace exactamente lo
que hacía antes un Flipper Zero: imitar el anuncio BLE del mando para
despertar al proyector desde reposo, sin tocar el vínculo real.

## `hogp/` — daemon HOGP + fallback ADB + auto_rebond

Ver `hogp/README.md` y `hogp/docs/field-notes.md` (causa raíz del fallo de
vínculo, análisis HCI, etc.). Desplegado como add-on de HA
(`addon-hogpd`, slug `a8434a44_hogpd`) en la Pi. Sin cambios de
comportamiento al fusionar — es exactamente el código de
`xiaomi-projector-ble-ha` en el momento de la fusión (commit `35ff812`,
v0.4.15).

## `wake-esp32/` — firmware + herramientas de flasheo

Ver `wake-esp32/RECUPERACION.md`. Firmware en
`wake-esp32/firmware/src/main.cpp`: Wi-Fi + servidor HTTP (`/ping`,
`/wake`) + el mismo payload BLE que usaba el Flipper. Flashear con
`wake-esp32/board.py flash-xiao-c3` (usa `--no-stub` internamente; placa
por USB al Mac). Credenciales Wi-Fi en `wake-esp32/firmware/src/secrets.h`
(gitignored, no se sube).

**IP de la placa fijada por reserva DHCP en el router**: `192.168.1.66`
(MAC Wi-Fi real `18:bf:1c:45:4b:70` — distinta de la MAC de fábrica que
se ve al flashear, por el spoofing de identidad BLE).

## Configuración en Home Assistant

Documentada (redactada, sin secretos) en
`github.com/davogr80/ha-config-snippets`:
- `rest_command.xiao_wake` → `GET http://192.168.1.66/wake`, `timeout: 14`
  (la ESP32 bloquea su servidor ~12s durante el anuncio BLE; sin ese
  margen la petición se corta sin reflejar el resultado real).
- `script.proyector_encender_ble` → smart socket si está apagado, si no
  llama a `rest_command.xiao_wake` con reintentos (hasta 3, parando en el
  primer 200/429).
- Resto de `rest_command.hogpd_*` (mando, commissioning) sin cambios.

## `addon-miprojlas2/` — la app fusionada de verdad

Un solo add-on de HA que hace TODO, en vez de repartir la lógica entre el
daemon y un `rest_command` suelto en `configuration.yaml`:

- Mando completo, fallback ADB, `auto_rebond` — igual que `hogp/addon-hogpd`
  (mismo binario Go, sin cambios de comportamiento ahí).
- **`POST /power_on`** (nuevo): reenvía al wake de la ESP32 (opción
  `wake_url`) con hasta 3 reintentos, parando en el primer 200/429. HA ya
  no necesita su propio bucle de reintentos en YAML — una sola llamada.
  No es el botón de encendido del mando (ese sigue sin existir en la API a
  propósito, ver comentario en `hogp/daemon_api.go`): es un camino aparte,
  de un solo sentido, que nunca toca el vínculo BLE real del mando.

**Instalación en paralelo** (recomendado): slug `miprojlas2`, puerto API
`8766` (el viejo `hogpd` sigue en `8765`) — pueden convivir mientras se
prueba, sin tocar lo que ya funciona. Cuando esté validado en campo, se
apunta `script.proyector_encender_ble` a `POST http://127.0.0.1:8766/power_on`
en vez de a `rest_command.xiao_wake` directo, y se puede retirar el add-on
viejo (`hogpd`) y el `rest_command.xiao_wake` de `configuration.yaml`.

## Estado al fusionar (16/12/2026)

Probado de extremo a extremo (camino viejo, vía `rest_command.xiao_wake`
directo): apagado real → `script.proyector_encender_ble` → ESP32 → BLE wake
→ proyector encendido. Mando, apagado y auto_rebond sin tocar.

**El add-on fusionado (`addon-miprojlas2`, con `/power_on`) está construido,
compilado y con tests en verde, pero AÚN NO DESPLEGADO ni probado en el Pi
real** — eso es el siguiente paso, en paralelo al add-on viejo.
