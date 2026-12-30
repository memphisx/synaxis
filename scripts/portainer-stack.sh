#!/bin/sh
# Render a standalone Web editor stack with no relative bind or config files.
set -eu
cd "$(dirname "$0")/.."
sed -e 's|^    file: ./deploy/haproxy.cfg$|    external: true\
    name: ${SYNAXIS_ROUTING:-synaxis_pilot_routing_v1}|' \
    -e 's|^  synaxis_admin:$|  synaxis_admin:\
    name: ${SYNAXIS_ADMIN_SECRET:-synaxis_pilot_admin}|' \
    -e 's|^  synaxis_clients:$|  synaxis_clients:\
    name: ${SYNAXIS_CLIENTS_SECRET:-synaxis_pilot_clients}|' \
    -e 's|^  synaxis_database:$|  synaxis_database:\
    name: ${SYNAXIS_DATABASE_SECRET:-synaxis_pilot_database}|' \
    -e 's|SYNAXIS_PORT:-8080|SYNAXIS_PORT:-18080|' docker-stack.yml
