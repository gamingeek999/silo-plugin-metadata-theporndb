#!/bin/sh
# Builds the plugin into dist/ and writes index.json. Needs Go 1.26 or newer.
set -e
cd "$(dirname "$0")"
v=$(sed -n 's/.*"version": "\(.*\)".*/\1/p' manifest.json)
for arch in amd64 arm64; do
	CGO_ENABLED=0 GOOS=linux GOARCH=$arch ${GO:-go} build -trimpath \
		-ldflags "-s -w -X main.version=$v" -o "dist/silo-plugin-metadata-theporndb-linux-$arch" .
done
${GO:-go} run ./catalog
