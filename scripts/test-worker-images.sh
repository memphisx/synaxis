#!/usr/bin/env bash
# Local images and disposable credentials on an internal Docker network.
set -euo pipefail
export SYNAXIS_WORKER_IMAGE=synaxis-worker:local
export SYNAXIS_SERVER=http://hub:8080 SYNAXIS_WORKER_NAME=fixture
d=$(mktemp -d)
project="worker-smoke-${d##*.}"
project=$(echo "$project" | tr "[:upper:]" "[:lower:]")
compose(){ docker compose -p "$project" -f docker-compose.worker.yml -f "$d/check.yml" "$@"; }
cleanup(){ compose down -v >/dev/null 2>&1; rm -f "$d/check.yml"; rmdir "$d"; }
trap cleanup EXIT
cat >"$d/check.yml" <<'YML'
networks:
  default:
    internal: true
services:
  hub:
    image: synaxis-client:local
    command: [-listen, "0.0.0.0:8080"]
    environment:
      SYNAXIS_CLIENTS: fixture=client-for-tests-only-123456789
      SYNAXIS_ADMIN: operator-for-tests-only-123456789
  worker:
    environment:
      SYNAXIS_KEY: client-for-tests-only-123456789
      SYNAXIS_API_PROFILES: /tmp/profiles.json
    entrypoint: ["/usr/bin/tini", "--", "sh", "-ec"]
    command:
      - |
        umask 077
        echo '{"demo":{"Model":"fixture","Endpoint":"http://localhost:8999/v1/chat/completions"}}' >/tmp/profiles.json
        exec synaxis -client fixture -server http://hub:8080 -local=false
YML
compose up -d --no-build --pull never
compose exec -T worker python - <<'PY'
from http.server import HTTPServer,BaseHTTPRequestHandler
import threading,json,urllib.request,time,base64
class Mock(BaseHTTPRequestHandler):
 def do_POST(self):
  self.send_response(200)
  self.end_headers()
  self.wfile.write(b'data: {"choices":[{"delta":{"content":"Container message"},"finish_reason":"stop"}]}\n\ndata: [DONE]\n\n')
s=HTTPServer(("127.0.0.1",8999),Mock)
threading.Thread(target=s.serve_forever,daemon=True).start()
def api(data=None):
 r=urllib.request.Request('http://hub:8080/api', data and json.dumps(data).encode(),{'Authorization':'Bearer operator-for-tests-only-123456789'})
 return urllib.request.urlopen(r,timeout=3).read()
for i in range(60):
 try: n=json.loads(api()).get('fixture',{})
 except Exception as e:
  if i>10: raise
  n={}
 if n.get('Machine',{}).get('APIModels'):break
 time.sleep(.5)
assert set(n['Tools'])=={'Codex','Hermes','Claude Code','Synaxis'},n.get('Tools')
print(n['Tools'])
api(dict(Action='start',Node='fixture',Tool='Synaxis',Profile='demo',Input='hello',OneShot={}))
for i in range(40):
 time.sleep(.5)
 sessions=json.loads(api())['fixture'].get('Sessions') or []
 if sessions and sessions[0]['Status']!='running': break
assert sessions and sessions[0]['Status']=='exited' and b'Container message' in base64.b64decode(sessions[0]['Output']),sessions
print('Container session passed')
PY
