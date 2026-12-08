#!/usr/bin/env bash
set -euo pipefail

# Deploy router-agent + orphe-core (linux/arm64) to an ASUSWRT router (e.g. RT-AC86U).
# Usage:
#   ./deploy/deploy-router.sh [user@host] [ssh_port] [remote_dir]
# Example:
#   ./deploy/deploy-router.sh beachdog@192.168.50.1 2022 /jffs/orphe-remote

ROUTER_TARGET="${1:-beachdog@192.168.50.1}"
SSH_PORT="${2:-2022}"
REMOTE_DIR="${3:-/jffs/orphe-remote}"

SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
ORPHE_BIN="${ORPHE_BIN:-$SCRIPT_DIR/../../binaries/linux-arm64/orphe-core}"
AGENT_BIN="$SCRIPT_DIR/dist/linux-arm64/router-agent"

if [[ ! -f "$ORPHE_BIN" ]]; then
  echo "Error: orphe-core binary not found at $ORPHE_BIN" >&2
  exit 1
fi
if [[ ! -f "$AGENT_BIN" ]]; then
  echo "Building linux/arm64 binaries..."
  (cd "$SCRIPT_DIR" && make build-linux-arm64)
fi

echo "==> Preparing directory $REMOTE_DIR on $ROUTER_TARGET:$SSH_PORT"
ssh -p "$SSH_PORT" "$ROUTER_TARGET" "mkdir -p $REMOTE_DIR/state"

echo "==> Uploading orphe-core (compressed over SSH; ASUSWRT Dropbear has no scp/sftp)"
gzip -c "$ORPHE_BIN" | ssh -p "$SSH_PORT" "$ROUTER_TARGET" "gunzip > $REMOTE_DIR/orphe-core && chmod +x $REMOTE_DIR/orphe-core"

echo "==> Uploading router-agent"
gzip -c "$AGENT_BIN" | ssh -p "$SSH_PORT" "$ROUTER_TARGET" "gunzip > $REMOTE_DIR/router-agent && chmod +x $REMOTE_DIR/router-agent"

echo "==> Installing start.sh / stop.sh helper scripts"
ssh -p "$SSH_PORT" "$ROUTER_TARGET" "cat > $REMOTE_DIR/start.sh << 'EOF'
#!/bin/sh
DIR=\"$REMOTE_DIR\"
killall router-agent 2>/dev/null || true
sleep 1
nohup \"\$DIR/router-agent\" \\
  --binary \"\$DIR/orphe-core\" \\
  --state \"\$DIR/state\" \\
  --web-target \"127.0.0.1:80\" \\
  --ssh-target \"192.168.50.1:2022\" \\
  --admin-listen \"127.0.0.1:19090\" \\
  > /tmp/router-agent.log 2>&1 &
echo \"router-agent started (PID: \$!). Logs: /tmp/router-agent.log\"
EOF
cat > $REMOTE_DIR/stop.sh << 'EOF'
#!/bin/sh
killall router-agent 2>/dev/null || true
echo \"router-agent stopped.\"
EOF
chmod +x $REMOTE_DIR/start.sh $REMOTE_DIR/stop.sh"

echo "==> Done! Start on router with:"
echo "    ssh -p $SSH_PORT $ROUTER_TARGET '$REMOTE_DIR/start.sh'"
