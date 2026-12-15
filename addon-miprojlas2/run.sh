#!/command/with-contenv bashio
# shellcheck shell=bash
#
# s6 supervisa el daemon en primer plano. El alta requiere habilitación explícita.
set -e

bashio::config.require 'peer' 'Define la MAC del proyector (XIAOMI_BLE_PEER)'
XIAOMI_BLE_PEER="$(bashio::config 'peer')"
export XIAOMI_BLE_PEER
API="$(bashio::config 'api')"

unset HOGPD_TOKEN
if bashio::config.has_value 'token'; then
    HOGPD_TOKEN="$(bashio::config 'token')"
    export HOGPD_TOKEN
fi

set -- --mode daemon --ha-addon --api "${API}" --passkey-fifo /run/hogpd-passkey.fifo
if bashio::config.has_value 'wake_url'; then
    WAKE_URL="$(bashio::config 'wake_url')"
    set -- "$@" --wake-url="${WAKE_URL}"
fi
if bashio::config.has_value 'adb_target'; then
    ADB_TARGET="$(bashio::config 'adb_target')"
    umask 077
    mkdir -p /data/.android
    chmod 0700 /data/.android
    export HOME=/data
    set -- "$@" --adb-target="${ADB_TARGET}"
    if bashio::config.has_value 'ha_adb_entity'; then
        set -- "$@" --ha-adb-entity="$(bashio::config 'ha_adb_entity')"
    fi
    if bashio::config.true 'auto_rebond'; then
        set -- "$@" --auto-rebond
        bashio::log.warning "HOGPD_AUTO_REBOND habilitado: ante un ciclo de reconexion inestable, el daemon borrara el vinculo y reempareja solo por ADB"
    fi
fi
if bashio::config.true 'commission'; then
    WINDOW="$(bashio::config 'commission_window')"
    PAIRING_METHOD="$(bashio::config 'pairing_method')"
    set -- "$@" --commission --pairing-method="${PAIRING_METHOD:-passkey}" --commission-window "${WINDOW}m"
    bashio::log.warning "HOGPD_COMMISSION habilitado por options: ventana explícita de ${WINDOW} min"
fi

bashio::log.warning "MIPROJLAS2 add-on fusionado (hogp + wake ESP32): instalacion en paralelo, PROVISIONAL (ver README.md del repo)"
exec /usr/bin/hogpd "$@"
