ARG BUILD_FROM=ghcr.io/home-assistant/aarch64-base:3.20
ARG GO_BUILD_IMAGE=golang:1.26-alpine
# BUILD_VERSION debe coincidir con daemonVersion en hogp/daemon_runtime.go
# (verificado en el builder abajo), NO con el "version:" del config.yaml de
# este add-on (ese es solo el numero de paquete de Supervisor).
ARG BUILD_VERSION=0.4.16
# Supervisor usa esta carpeta (addon-miprojlas2/) como contexto de build, no
# la raiz del repo monorepo, asi que el codigo Go (en hogp/) no esta
# disponible por COPY local. El builder clona el repo fusionado en
# build-time y compila desde hogp/.
# REPO_REF fija un SHA exacto (no una rama) a proposito: ver el mismo
# razonamiento en hogp/addon-hogpd/Dockerfile — "refs/heads/main" no cambia
# de texto entre despliegues y Docker reutiliza el clon viejo.
ARG REPO_URL=https://github.com/davogr80/miprojlas2-ble-control.git
ARG REPO_REF=708866cc1599aca4a585cee6457051281fac11ee

# --- builder: clona el repo fusionado y compila el binario Linux/ARM64 desde hogp/.
FROM ${GO_BUILD_IMAGE} AS builder
ARG REPO_URL
ARG REPO_REF
ARG BUILD_VERSION
RUN apk add --no-cache git
WORKDIR /src
RUN git init -q . \
    && git fetch --depth 1 "${REPO_URL}" "${REPO_REF}" \
    && git checkout --detach FETCH_HEAD
WORKDIR /src/hogp
RUN { grep -Fxq "const daemonVersion = \"${BUILD_VERSION}\"" daemon_runtime.go \
     || { echo "El código de ${REPO_REF}/hogp no coincide con BUILD_VERSION=${BUILD_VERSION}" >&2; exit 1; }; }
RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags "-X main.buildSHA=${REPO_REF}" -o /out/hogpd-local-pair .

# --- imagen final del add-on ---
FROM ${BUILD_FROM}
ARG BUILD_VERSION
ENV DBUS_SYSTEM_BUS_ADDRESS=unix:path=/run/dbus/system_bus_socket

COPY --from=builder /out/hogpd-local-pair /usr/bin/hogpd
COPY run.sh /etc/services.d/hogpd/run
COPY finish.sh /etc/services.d/hogpd/finish
RUN chmod 0755 /usr/bin/hogpd /etc/services.d/hogpd/run /etc/services.d/hogpd/finish

LABEL \
  io.hass.name="Proyector MiProjLAS2 (mando + ESP32, provisional)" \
  io.hass.description="PROVISIONAL, instalacion en paralelo: fusion de xiaomi-projector-ble-ha + projector-usb. Mando HOGP completo + POST /power_on que reenvia a la ESP32 de wake" \
  io.hass.arch="aarch64" \
  io.hass.type="addon" \
  io.hass.version="${BUILD_VERSION}"

# Sin CMD/ENTRYPOINT propios: la imagen base de HA ya define
# ENTRYPOINT ["/init"] (s6-overlay).
