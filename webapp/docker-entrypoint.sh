#!/bin/sh
# Migrates, then serves. A failed migration stops the container before the new
# version answers any request.
set -eu

node ace.js migration:run --force

# exec: Node must receive the SIGTERM of `docker stop` itself.
exec node bin/server.js
