#!/bin/bash
# Compares what Claude would read without any tool, with rtk and with tersa,
# running real commands in prepared copies of Express, Cobra and zod (the same
# ones as ab-fail.sh). No Claude usage.
# Needs: git, node, npm, go, rtk and tersa.   Usage: bench/compare.sh
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
TERSA="${TERSA:-tersa}"
work="${WORK:-$(mktemp -d /tmp/tersa-compare.XXXXXX)}"
export TERSA_HOME="$work/tersa-home" # keeps this out of your `tersa stats`
if [ ! -d "$work/express" ]; then
  git clone -q https://github.com/expressjs/express.git "$work/express"
fi
cd "$work/express"
git checkout -q -- .
git -c advice.detachedHead=false checkout -q 43fca52d # same history for everybody
[ -d node_modules ] || npm install --no-audit --no-fund --silent
echo "// bench change" >> lib/response.js
echo "note" > notes.txt
printf 'function f() {\n  return 1 \n}\n' > bench-lint.js
sed -i.bak "s/assert.strictEqual(app.enabled('foo'), false)/assert.strictEqual(app.enabled('foo'), true)/" test/config.js
rm -f test/config.js.bak
cat > bench-crash.js <<'JS'
for (let i = 0; i < 3000; i++) {
  console.log(`2026-01-01 INFO batch ${i} done in ${i % 17}ms`)
  if (i === 2500) console.log('WARN rare warning at 2500')
}
throw new TypeError('amount is undefined')
JS
if [ ! -d "$work/cobra" ]; then
  git clone -q --depth 1 --branch v1.8.1 https://github.com/spf13/cobra.git "$work/cobra"
  cd "$work/cobra"
  sed -i.bak 's/^func TestChildCommand(t \*testing.T) {$/&\n\tif got := len(EmptyRun2()); got != 3 {\n\t\tt.Errorf("Unexpected number of names: got %d, want 3", got)\n\t}/' command_test.go
  rm -f command_test.go.bak && printf 'package cobra\n\nfunc EmptyRun2() []string { return []string{"a", "b"} }\n' > names_test.go
fi
if [ ! -d "$work/zod" ]; then
  mkdir -p "$work/zod" && cd "$work/zod"
  npm pack --silent zod@4.1.8 > /dev/null && tar xzf zod-4.1.8.tgz && mv package/src src && rm -rf package zod-4.1.8.tgz
  find src -type d \( -name tests -o -name benchmarks \) -prune -exec rm -rf {} +
  echo '{"name":"zod-src","private":true,"type":"module","devDependencies":{"typescript":"5.9.3"}}' > package.json
  echo '{"compilerOptions":{"strict":true,"noEmit":true,"target":"es2022","lib":["es2022","dom"],"module":"nodenext","moduleResolution":"nodenext","skipLibCheck":true,"types":[]},"include":["src"]}' > tsconfig.json
  npm install --no-audit --no-fund --silent
  sed -i.bak '34s/issues:/problems:/' src/v4/core/schemas.ts
  sed -i.bak 's/^  counter = 0;$/  counter = "0";/' src/v4/core/to-json-schema.ts
  find src -name '*.bak' -delete
fi
(cd "$work/cobra" && go test ./... > /dev/null 2>&1 || true) # downloads and builds what it needs
"$TERSA" compare "$here/compare.json" "$work/express"
