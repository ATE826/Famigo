#!/bin/sh
# Upload source/configuration first, then run this from /opt/famigo.
set -eu
release_id=${1:?Specify a unique release ID}
notes_file=${2:?Specify a UTF-8 file or --skip-notification}
if [ "$notes_file" != "--skip-notification" ]; then
    test -s "$notes_file"
fi
build_option=${3:---build}
case "$build_option" in --build|--no-build) ;; *) echo 'Use --build or --no-build' >&2; exit 2;; esac
docker compose --env-file .env --env-file secrets.env -f docker-compose.yml -f compose.production.yml up -d "$build_option" --wait --wait-timeout 120
curl --fail --silent --show-error --resolve famigoapp.ru:443:127.0.0.1 https://famigoapp.ru/api/health
if [ "$notes_file" != "--skip-notification" ]; then
    python3 deployment/announce-release.py "$release_id" "$notes_file"
fi
