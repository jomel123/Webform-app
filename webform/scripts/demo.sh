#!/usr/bin/env bash
set -euo pipefail

# Load .env if present
if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BASE_URL="${BASE_URL:-http://localhost:8080}"
API_KEY="${API_KEY:-${DEMO_API_KEY:-}}"

if [[ -z "$API_KEY" ]]; then
  echo "error: API_KEY or DEMO_API_KEY must be set (see .env.example)" >&2
  exit 1
fi

echo "==> Creating form..."
FORM_RESP=$(curl -sf -X POST "$BASE_URL/api/v1/forms" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: $API_KEY" \
  -d '{
    "name": "Newsletter Signup",
    "definition": {
      "fields": [
        {"id": "email", "type": "email", "label": "Email", "required": true},
        {"id": "name", "type": "text", "label": "Name", "required": false,
         "validation": {"min_length": 2, "max_length": 100}}
      ]
    }
  }')
FORM_ID=$(echo "$FORM_RESP" | python3 -c "import sys,json; print(json.load(sys.stdin)['id'])")
echo "    Form ID: $FORM_ID"

echo "==> Publishing form..."
curl -sf -X POST "$BASE_URL/api/v1/forms/$FORM_ID/publish" \
  -H "X-API-Key: $API_KEY" > /dev/null
echo "    Published."

echo "==> Fetching public form definition..."
curl -sf "$BASE_URL/public/forms/$FORM_ID" | python3 -m json.tool | head -20

echo "==> Submitting..."
SUB_RESP=$(curl -sf -X POST "$BASE_URL/public/forms/$FORM_ID/submit" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: demo-submit-1" \
  -d '{"email": "demo@example.com", "name": "Demo User"}')
echo "$SUB_RESP" | python3 -m json.tool

echo "==> Listing submissions..."
curl -sf "$BASE_URL/api/v1/forms/$FORM_ID/submissions" \
  -H "X-API-Key: $API_KEY" | python3 -m json.tool

echo "==> Fetching audit logs..."
curl -sf "$BASE_URL/api/v1/audit-logs?limit=5" \
  -H "X-API-Key: $API_KEY" | python3 -m json.tool

echo ""
echo "Demo complete. Run load test with:"
echo "  make loadgen FORM_ID=$FORM_ID"
