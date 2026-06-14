#!/bin/sh
# docker-entrypoint.sh - Entrypoint for Storage Service container
# Waits for critical dependencies before starting the application.

set -e

# Wait for a TCP host:port to be reachable
wait_for_tcp() {
    host="$1"
    port="$2"
    label="$3"
    max_attempts="${4:-30}"

    echo "Waiting for $label at $host:$port..."
    for i in $(seq 1 "$max_attempts"); do
        if nc -z "$host" "$port" 2>/dev/null; then
            echo "$label is available."
            return 0
        fi
        echo "$label not ready yet (attempt $i/$max_attempts)..."
        sleep 2
    done
    echo "ERROR: $label did not become available in time."
    return 1
}

# Wait for MongoDB to be available
wait_for_mongodb() {
    if [ -n "$MONGODB_URI" ]; then
        # Extract host from mongodb URI
        # Handles: mongodb://user:pass@host:port/db?options
        hostport=$(echo "$MONGODB_URI" | sed -n 's|mongodb://[^@]*@\([^/]*\).*|\1|p')
        if [ -z "$hostport" ]; then
            hostport=$(echo "$MONGODB_URI" | sed -n 's|mongodb://\([^/]*\).*|\1|p')
        fi

        if [ -n "$hostport" ]; then
            db_host=$(echo "$hostport" | cut -d':' -f1)
            db_port=$(echo "$hostport" | cut -d':' -f2)
            [ -z "$db_port" ] && db_port=27017

            wait_for_tcp "$db_host" "$db_port" "MongoDB"
        fi
    fi
}

# Wait for ClamAV to be available
wait_for_clamav() {
    if [ -n "$CLAMAV_ADDRESS" ]; then
        host=$(echo "$CLAMAV_ADDRESS" | cut -d':' -f1)
        port=$(echo "$CLAMAV_ADDRESS" | cut -d':' -f2)
        [ -z "$port" ] && port=3310

        wait_for_tcp "$host" "$port" "ClamAV" 30 || true
    fi
}

# Main
wait_for_mongodb
wait_for_clamav

echo "Starting Storage Service..."
exec "$@"
