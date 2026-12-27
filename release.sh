#!/bin/sh
# Publishes the version in the manifest. Needs Go, and gh signed in to the
# account that owns the repository.
set -e
cd "$(dirname "$0")"
v=$(sed -n 's/.*"version": "\(.*\)".*/\1/p' manifest.json)
[ -z "$(git status --porcelain)" ] || { echo "commit your changes first" >&2; exit 1; }
${GO:-go} test ./...
sh build.sh
git push -u origin main
# The files go up before the catalog that points at them.
gh release create "v$v" dist/*-linux-* --target "$(git rev-parse HEAD)" --title "v$v" --notes "${NOTES:-Version $v}"
git add index.json
git commit -m "Publish $v to the catalog"
git push origin main
