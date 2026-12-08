#!/usr/bin/env bash
set -euo pipefail

# Deploy console-ui + orphe-core (linux/arm64) to an Ubuntu VM.
# Usage:
#   ./deploy/deploy-ubuntu.sh [user@host] [remote_dir] [arch]
# Example:
#   ./deploy/deploy-ubuntu.sh parallels@192.168.55.135 ~/orphe-remote-console arm64

UBUNTU_TARGET="${1:-parallels@192.168.55.135}"
REMOTE_DIR="${2:-~/orphe-remote-console}"
ARCH="${3:-arm64}"

SCRIPT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
ORPHE_BIN="${ORPHE_BIN:-$SCRIPT_DIR/../../binaries/linux-$ARCH/orphe-core}"
UI_BIN="$SCRIPT_DIR/dist/linux-$ARCH/console-ui"

if [[ ! -f "$ORPHE_BIN" ]]; then
  echo "Error: orphe-core binary not found at $ORPHE_BIN" >&2
  exit 1
fi
if [[ ! -f "$UI_BIN" ]]; then
  echo "Building linux/$ARCH binaries..."
  (cd "$SCRIPT_DIR" && make "build-linux-$ARCH")
fi

echo "==> Preparing $REMOTE_DIR on $UBUNTU_TARGET"
ssh "$UBUNTU_TARGET" "mkdir -p $REMOTE_DIR/state"

echo "==> Uploading orphe-core and console-ui"
scp -C "$ORPHE_BIN" "$UI_BIN" "$UBUNTU_TARGET:$REMOTE_DIR/"

echo "==> Installing start.sh / stop.sh helper scripts"
ssh "$UBUNTU_TARGET" "chmod +x $REMOTE_DIR/orphe-core $REMOTE_DIR/console-ui && cat > $REMOTE_DIR/start.sh << 'EOF'
#!/usr/bin/env bash
set -e
DIR=\"\$(cd \"\$(dirname \"\$0\")\" && pwd)\"
pkill -f \"\$DIR/console-ui\" 2>/dev/null || true
sleep 1
nohup \"\$DIR/console-ui\" \\
  --binary \"\$DIR/orphe-core\" \\
  --state \"\$DIR/state\" \\
  --listen \":8090\" \\
  --router-web-listen \":18080\" \\
  --router-host \"192.168.50.1\" \\
  > \"\$DIR/console-ui.log\" 2>&1 &
echo \"console-ui started (PID: \$!). Portal: http://\$(hostname -I | awk '{print \$1}'):8090\"
EOF
cat > $REMOTE_DIR/stop.sh << 'EOF'
#!/usr/bin/env bash
DIR=\"\$(cd \"\$(dirname \"\$0\")\" && pwd)\"
pkill -f \"\$DIR/console-ui\" 2>/dev/null || true
echo \"console-ui stopped.\"
EOF
chmod +x $REMOTE_DIR/start.sh $REMOTE_DIR/stop.sh"

echo "==> Done! Start on Ubuntu VM with:"
echo "    ssh $UBUNTU_TARGET '$REMOTE_DIR/start.sh'"
