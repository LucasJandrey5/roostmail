#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
env_file=${ROOSTMAIL_ENV_FILE:-$root/deploy/.env.production}
project=${ROOSTMAIL_PROJECT:-roostmail}
compose() {
  if [ "${ROOSTMAIL_TRAEFIK:-0}" = 1 ]; then
    docker compose --project-name "$project" --env-file "$env_file" \
      -f "$root/deploy/compose.production.yaml" -f "$root/deploy/compose.traefik.yaml" "$@"
  else
    docker compose --project-name "$project" --env-file "$env_file" \
      -f "$root/deploy/compose.production.yaml" "$@"
  fi
}
require_config() {
  test -f "$env_file" || { echo 'Run init first.' >&2; exit 1; }
  compose config --quiet
}

case ${1:-} in
  up|stop|backup|restore)
    exec 9>"${env_file}.${project}.lock"
    flock -n 9 || { echo 'Another production operation is running.' >&2; exit 1; }
    ;;
esac

case ${1:-help} in
  init)
    test ! -e "$env_file" || { echo 'Configuration already exists; left unchanged.' >&2; exit 1; }
    case ${APP_ORIGIN:-} in
      https://*/*|https://*\?*|https://*\#*|https://*@*) echo 'APP_ORIGIN must be an HTTPS origin without a path.' >&2; exit 1 ;;
      https://?*) ;;
      *) echo 'Set APP_ORIGIN to the public HTTPS origin.' >&2; exit 1 ;;
    esac
    umask 077
    password=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
    version=$(cat "$root/VERSION")
    (set -C; cat > "$env_file" <<CONFIG
APP_ORIGIN=$APP_ORIGIN
APP_PORT=3100
ROOSTMAIL_VERSION=$version
ROOSTMAIL_IMAGE_PREFIX=roostmail
POSTGRES_PASSWORD=$password
TRUSTED_PROXY_CIDRS=
CONFIG
    )
    echo 'Private production configuration created.'
    ;;
  build)
    require_config
    compose build
    ;;
  up)
    require_config
    # Stop writers before migrations, including upgrades of existing installations.
    compose stop frontend api worker
    compose up -d --wait --wait-timeout 120 postgres redis
    compose run --rm --no-deps init
    compose run --rm --no-deps migrate up
    compose up -d --wait --wait-timeout 180 api worker frontend
    ;;
  stop)
    require_config
    compose stop
    ;;
  status)
    require_config
    compose ps
    ;;
  logs)
    require_config
    compose logs --tail=60 -f api worker frontend
    ;;
  backup)
    require_config
    if [ "$#" -ge 2 ]; then
      destination=$2
    else
      destination=${ROOSTMAIL_BACKUP_ROOT:?Set ROOSTMAIL_BACKUP_ROOT or pass a destination}/$(date -u '+%Y%m%dT%H%M%SZ')
    fi
    case $destination in /*) ;; *) echo 'Backup path must be absolute.' >&2; exit 1 ;; esac
    case $destination in "$root"|"$root"/*) echo 'Store backups outside the checkout.' >&2; exit 1 ;; esac
    test ! -e "$destination" || { echo 'Backup destination already exists.' >&2; exit 1; }
    umask 077
    mkdir -p "$destination"
    # Keep interrupted/failed backups visibly incomplete.
    touch "$destination/INCOMPLETE"
    compose stop frontend api worker
    trap 'compose start --wait --wait-timeout 180 api worker frontend >/dev/null' EXIT HUP INT TERM
    compose exec -T postgres pg_dump -U roostmail -d roostmail -Fc > "$destination/database.dump"
    compose run --rm --no-deps -T --user 0 --entrypoint /bin/sh \
      -v "$destination:/backup" init -ec 'umask 077; tar -czf /backup/private-files.tar.gz -C / keys files'
    cp "$env_file" "$destination/production.env"
    cp "$root/VERSION" "$destination/VERSION"
    (cd "$destination" && sha256sum database.dump private-files.tar.gz production.env VERSION > SHA256SUMS)
    rm "$destination/INCOMPLETE"
    echo 'Consistent database, keys, attachments and configuration backup completed.'
    ;;
  restore)
    require_config
    source=${2:?Pass an absolute complete backup directory}
    case $source in /*) ;; *) echo 'Backup path must be absolute.' >&2; exit 1 ;; esac
    test ! -e "$source/INCOMPLETE" || { echo 'Backup is incomplete.' >&2; exit 1; }
    (cd "$source" && sha256sum -c SHA256SUMS)
    cmp -s "$source/VERSION" "$root/VERSION" || { echo 'Restore using the original release first.' >&2; exit 1; }
    for volume in postgres_data redis_data auth_keys mail_files; do
      if docker volume inspect "${project}_$volume" >/dev/null 2>&1; then
        echo 'Restore requires a new project with no existing data volumes.' >&2
        exit 1
      fi
    done
    compose up -d --wait --wait-timeout 120 postgres redis
    compose run --rm --no-deps init
    compose run --rm --no-deps -T --user 0 --entrypoint /bin/sh \
      -v "$source:/backup:ro" init -ec 'tar -xzf /backup/private-files.tar.gz -C /'
    compose exec -T postgres pg_restore -U roostmail -d roostmail --exit-on-error < "$source/database.dump"
    compose up -d --wait --wait-timeout 180 api worker frontend
    echo 'Restore completed in the new project.'
    ;;
  compose)
    require_config
    shift
    compose "$@"
    ;;
  *)
    echo 'Usage: production.sh {init|build|up|stop|status|logs|backup ABSOLUTE_PATH|restore ABSOLUTE_PATH|compose ARGS...}'
    ;;
esac
