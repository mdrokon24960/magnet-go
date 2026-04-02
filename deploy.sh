#!/usr/bin/env bash
# =============================================================
# deploy.sh — Magnet backend deployment (Azure B2ats_v2)
# Hosts only the Go microservices + Postgres + Redis + RabbitMQ
# Frontends connect remotely via the VM's public IP.
# Usage: bash deploy.sh
# =============================================================
set -euo pipefail

GREEN='\033[0;32m'; YELLOW='\033[1;33m'; RED='\033[0;31m'; BOLD='\033[1m'; NC='\033[0m'
log()  { echo -e "${GREEN}[DEPLOY]${NC} $*"; }
warn() { echo -e "${YELLOW}[WARN]${NC}  $*"; }
die()  { echo -e "${RED}[ERROR]${NC} $*"; exit 1; }

# ── 1. Install Docker if missing ──────────────────────────────
if ! command -v docker &>/dev/null; then
  log "Docker not found — installing..."
  curl -fsSL https://get.docker.com | sudo sh
  sudo usermod -aG docker "$USER"
  warn "Docker installed. Log out and back in, then re-run this script."
  exit 0
fi

if ! docker compose version &>/dev/null; then
  die "Docker Compose V2 missing. Run: sudo apt-get install docker-compose-plugin"
fi

log "Docker $(docker --version | cut -d' ' -f3 | tr -d ',')"

# ── 2. Validate .env ─────────────────────────────────────────
if [ ! -f .env ]; then
  cp .env.example .env
  die ".env was missing — created from .env.example. Fill in all values, then re-run."
fi

if grep -q "CHANGE_ME\|YOUR_KEY\|YOUR_VM" .env 2>/dev/null; then
  die ".env still has placeholder values. Edit it: nano .env"
fi

log ".env OK ✓"

# ── 3. Pull base images & build services ──────────────────────
log "Building all backend services (this takes ~3-5 min first time)..."
docker compose -f docker-compose.yml -f docker-compose.prod.yml build --parallel

# ── 4. Start everything ─────────────────────────────────────
log "Starting all services..."
docker compose -f docker-compose.yml -f docker-compose.prod.yml up -d --remove-orphans

# ── 5. Health check ────────────────────────────────────────
log "Waiting for nginx health endpoint..."
for i in $(seq 1 30); do
  if curl -sf http://localhost/health &>/dev/null; then
    log "Healthy ✓"; break
  fi
  echo -n "."; sleep 2
done
echo ""

# ── 6. Print summary ───────────────────────────────────────
VM_IP=$(curl -sf --max-time 2 "http://169.254.169.254/metadata/instance/network/interface/0/ipv4/ipconfig/0/publicIpAddress?api-version=2021-02-01&format=text" 2>/dev/null || echo "<YOUR_VM_IP>")

echo ""
echo -e "${BOLD}════════════════════════════════════════════${NC}"
echo -e "${GREEN}  ✅  Magnet backend deployed!${NC}"
echo -e "${BOLD}════════════════════════════════════════════${NC}"
echo ""
echo -e "  API base URL : ${BOLD}http://${VM_IP}${NC}"
echo -e "  Health check : ${BOLD}http://${VM_IP}/health${NC}"
echo ""
echo -e "  Set this in your frontend .env:"
echo -e "  ${BOLD}VITE_API_BASE=http://${VM_IP}${NC}"
echo ""
docker compose -f docker-compose.yml -f docker-compose.prod.yml ps --format "table {{.Name}}\t{{.Status}}"
echo ""
echo -e "${YELLOW}  ⚠  Azure NSG: make sure port 80 is open (Inbound rule for HTTP).${NC}"
