#!/bin/bash
set -e
umask 077
cd /Users/david/Projects/projector-usb
source /Users/david/.hermes/.env
export HASS_TOKEN
exec .venv/bin/python -u bridge.py
