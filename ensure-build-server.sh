#!/usr/bin/env bash
set -e

if [ -f /tmp/kmcd-render.pid ]; then
    kill "$(cat /tmp/kmcd-render.pid)" 2>/dev/null || true
    rm -f /tmp/kmcd-render.pid
fi
pkill -f "kmcd-render" 2>/dev/null || true

go build -o /tmp/kmcd-render ./cmd/kmcd-render
/tmp/kmcd-render </dev/null >/tmp/kmcd-render.log 2>&1 &
echo $! > /tmp/kmcd-render.pid

for _ in $(seq 1 100); do
    if curl --output /dev/null --silent --head --fail http://127.0.0.1:7001; then
        echo "build server started"
        exit 0
    fi
    sleep 0.1
done

echo "build server failed to start:" >&2
cat /tmp/kmcd-render.log >&2
exit 1
