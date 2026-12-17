#!/bin/sh
set -e

echo "Waiting for PostgreSQL to be ready..."
until pg_isready -h "$DB_HOST" -p "$DB_PORT" -U "$DB_USER" 2>/dev/null; do
  sleep 1
done
echo "PostgreSQL is ready."

echo "Running database migrations..."
migrate -database "postgres://${DB_USER}:${DB_PASSWORD}@${DB_HOST}:${DB_PORT}/${DB_NAME}?sslmode=${DB_SSLMODE}" \
        -path ./db/migrations up
echo "Migrations complete."

echo "Starting server on port ${SERVER_PORT:-8080}..."
# LOG_FILE set (prod): append all server output to that file — a host-mounted
# path, so the same file survives container removal and every new container
# keeps appending to it. Rotation/compression is handled by logrotate on the
# host. Unset (local dev): plain stdout, `docker logs` as usual.
if [ -n "$LOG_FILE" ]; then
  exec ./server >> "$LOG_FILE" 2>&1
fi
exec ./server
