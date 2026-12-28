#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
out=${1:-"$root/demo/dist"}
mkdir -p "$out"
out=$(cd "$out" && pwd)
sql=${SQLJS_DIR:-"$root/demo/node_modules/sql.js"}
if ! test -e "$sql/dist/sql-wasm.js"; then
  echo "Run npm ci --prefix demo to install sql.js." >&2
  exit 1
fi
(cd ailang && GOOS=js GOARCH=wasm go build -trimpath -ldflags='-s -w' -o "$out/app.wasm" ./cmd/browser)
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
cp "$sql/dist/sql-wasm.js" "$sql/dist/sql-wasm.wasm" "$out/"
cp "$sql/LICENSE" "$out/SQLJS-LICENSE.txt"
cp "$sql/AUTHORS" "$out/SQLJS-AUTHORS.txt"
cp LICENSE "$out/LICENSE"
cp ailang/GO-LICENSE.txt ailang/oncall.ail demo/bridge.js db/schema.sql db/queries.json web/app.js web/style.css "$out/"
sed -e '/<script src="\/app.js"/i\
  <script src="/wasm_exec.js" defer></script>\
  <script src="/sql-wasm.js" defer></script>\
  <script src="/bridge.js" defer></script>' \
 -e '/<h2>Sign in to OnCall<\/h2>/a\
        <p class="local-note">Choose a role to explore the app. Your changes are saved in this browser.</p>' \
 -e 's/Sign in to OnCall/Try OnCall/' -e 's/Demo accounts/AILang 0.4 demo/' \
 -e 's/OnCall · AILang 0.4/AILang 0.4 · Data stored in this browser/' web/index.html > "$out/index.html"
cat >> "$out/style.css" <<'CSS'
.local-note {font-size:1rem;line-height:1.5;color:#476463;margin:-12px 0 24px}
#login > :not(#login-error) {display:none}
.credentials .divider {margin:16px 0 18px; font-weight:600; color:var(--green)}
.credentials .demo button {min-height:130px;font-size:1rem;gap:5px;justify-content:flex-start}
.credentials .demo small {font-size:14px}
.credentials .demo #demo-admin {background:var(--green);color:white}
.credentials .demo #demo-admin:hover {background:var(--hover)}
.credentials .demo #demo-admin svg,.credentials .demo #demo-admin small {color:#dcf8ee}
@media(max-width:370px) {.credentials .demo {grid-template-columns:1fr}}
CSS
