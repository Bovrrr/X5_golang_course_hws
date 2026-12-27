#!/usr/bin/env bash
# Demo for the defense. Press Enter to run the next step.
# Needs: docker compose, curl, jq and a filled .env.
set -euo pipefail
cd "$(dirname "$0")"
set -a; source .env; set +a
B=http://localhost:8080

step() { echo; echo "=== $1"; read -r; }
call() { curl -sS -w '  -> HTTP %{http_code}\n' "$@"; }
wait_ready() { until curl -sf $B/health >/dev/null; do sleep 1; done; }

step "1. Поднимаю базу, три сервиса и шлюз"
docker compose up -d --build
wait_ready
docker compose ps --format 'table {{.Service}}\t{{.Status}}\t{{.Ports}}'
call $B/health

step "2. Без токена доступа нет"
call $B/api/v1/orders

step "3. Получаю токен"
TOKEN=$(curl -sS -X POST $B/api/v1/auth/token \
  -d "{\"login\":\"$AUTH_LOGIN\",\"password\":\"$AUTH_PASSWORD\"}" | jq -r .token)
AUTH="Authorization: Bearer $TOKEN"
echo "${TOKEN:0:20}..."

step "4. Добавляю товар в каталог"
PRODUCT=$(curl -sS -X POST $B/api/v1/products -H "$AUTH" -d '{"name":"Keyboard","price":500000}')
echo "$PRODUCT" | jq
PID_=$(echo "$PRODUCT" | jq .id)

step "5. Кладу две штуки в корзину: цену берёт сервис корзины из каталога по gRPC"
call -X PUT $B/api/v1/cart/items/$PID_ -H "$AUTH" -d '{"quantity":2}'

step "6. Оформляю заказ из корзины"
ORDER=$(curl -sS -X POST $B/api/v1/cart/checkout -H "$AUTH")
echo "$ORDER" | jq
ID=$(echo "$ORDER" | jq .id)
call $B/api/v1/cart -H "$AUTH"

step "7. new -> processing"
call -X PATCH $B/api/v1/orders/$ID/status -H "$AUTH" -d '{"status":"processing"}'

step "8. processing -> new запрещён"
call -X PATCH $B/api/v1/orders/$ID/status -H "$AUTH" -d '{"status":"new"}'

step "9. Останавливаю сервис заказов: шлюз отвечает 503, а не падает"
docker compose stop orders
call $B/api/v1/orders/$ID -H "$AUTH"

step "10. Возвращаю сервис: данные в базе"
docker compose start orders
wait_ready
curl -sS $B/api/v1/orders/$ID/history -H "$AUTH" | jq

step "11. Один request_id виден в логах шлюза и сервиса, и виден graceful shutdown"
docker compose logs orders --tail 8
docker compose logs gateway --tail 3
