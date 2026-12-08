#!/usr/bin/env bash
set -euo pipefail

# Deploy single-process low-memory orphe-core (linux/mipsle) to constrained
# ASUSWRT routers without /jffs (e.g. RT-AC53, MT7620, 60MB RAM, Linux 2.6.36).
# Usage:
#   ./deploy/deploy-router-lite.sh [user@host] [ssh_port] [remote_dir] [mem_limit_mb]
# Example:
#   ./deploy/deploy-router-lite.sh admin@192.168.50.76 22 /tmp/orphe-remote 6

ROUTER_TARGET="${1:-admin@192.168.50.76}"
SSH_PORT="${2:-22}"
REMOTE_DIR="${3:-/tmp/orphe-remote}"
MEM_LIMIT_MB="${4:-6}"

RELAY_ADDR="/dns4/orphecore.relay.oprueba.com/udp/4004/quic-v1/p2p/12D3KooWCZym6tA5nibhmLBJMTK5v8oigsXLoV8qoo5U7LE264qS"
ID_ADDR="/dns4/orphecore.relay.oprueba.com/udp/4014/quic-v1/p2p/12D3KooWNh2B9kW1P2eyKAGpMaGVvduATDGQAMeK8jkgqpE63Hgy"

SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
ORPHE_BIN="${ORPHE_BIN:-$SCRIPT_DIR/../../binaries/linux-mipsle/orphe-core}"

if [[ ! -f "$ORPHE_BIN" ]]; then
  echo "Error: linux-mipsle orphe-core binary not found at $ORPHE_BIN" >&2
  exit 1
fi

echo "==> Preparing directory $REMOTE_DIR on $ROUTER_TARGET:$SSH_PORT"
ssh -p "$SSH_PORT" "$ROUTER_TARGET" "killall orphe-core 2>/dev/null || true; mkdir -p $REMOTE_DIR/state"

echo "==> Uploading slim linux-mipsle orphe-core (compressed over SSH)"
gzip -1 -c "$ORPHE_BIN" | ssh -p "$SSH_PORT" "$ROUTER_TARGET" "gunzip > $REMOTE_DIR/orphe-core && chmod +x $REMOTE_DIR/orphe-core"

echo "==> Installing start.sh / stop.sh (single-process low-memory mode)"
ssh -p "$SSH_PORT" "$ROUTER_TARGET" "cat > $REMOTE_DIR/start.sh << 'INNER_EOF'
#!/bin/sh
DIR=\"$REMOTE_DIR\"
killall orphe-core 2>/dev/null || true
sleep 1
mkdir -p \"\$DIR/state\"
GOGC=20 GOMEMLIMIT=${MEM_LIMIT_MB}MiB ORPHE_LOW_MEMORY=1 \\
  \"\$DIR/orphe-core\" start \\
  --embedded \\
  --low-memory \\
  --mem-limit-mb ${MEM_LIMIT_MB} \\
  --state \"\$DIR/state\" \\
  --listen 0.0.0.0 \\
  --api-listen 127.0.0.1:18700 \\
  --metrics-listen 127.0.0.1:19090 \\
  --relay \"$RELAY_ADDR\" \\
  --identification \"$ID_ADDR\" \\
  --ready-file \"\$DIR/ready.json\" \\
  > /tmp/orphe-router.log 2>&1 &
echo \"orphe-core started (PID: \$!). Logs: /tmp/orphe-router.log\"
INNER_EOF
cat > $REMOTE_DIR/stop.sh << 'INNER_EOF'
#!/bin/sh
killall orphe-core 2>/dev/null || true
echo \"orphe-core stopped.\"
INNER_EOF
chmod +x $REMOTE_DIR/start.sh $REMOTE_DIR/stop.sh"

echo "==> Done! Start on router with:"
echo "    ssh -p $SSH_PORT $ROUTER_TARGET '$REMOTE_DIR/start.sh'"
