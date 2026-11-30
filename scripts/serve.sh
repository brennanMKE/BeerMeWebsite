#!/bin/sh
# Run the built server from the repository root (reads .env there).
cd "$(dirname "$0")/.." && exec ./bin/beerme "$@"
