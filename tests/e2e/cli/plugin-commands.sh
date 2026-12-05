#!/bin/sh
# Runs the commands the plugins declare through numen-cli over a temporary vault, with mock models
# and no network: transcribe, recognize, import and proofread, then scan, and searches for the text
# each one made.
#
#   unshare -rn sh -c 'ip link set lo up && tests/e2e/cli/plugin-commands.sh'
set -eu

repo=$(cd "$(dirname "$0")/../../.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/numen-cli-e2e.XXXXXX")

mkdir -p "$work/bin" "$work/vault/talks" "$work/vault/books" "$work/config" "$work/cache"
(cd "$repo/apps/desktop" && go build -tags numen_debug -o "$work/bin/numen-cli" ./cmd/numen-cli)
for plugin in engines-transcription engines-ocr tools-media-importer tools-proofreading; do
	(cd "$repo/plugins/$plugin" && mkdir -p bin && go build -tags numen_debug -o "bin/$plugin" ./backend)
done

printf '# Lectures\n\nA note about the talks.\n' >"$work/vault/lectures.md"
cp "$repo/tests/e2e/desktop/fixtures/lecture.wav" "$work/vault/talks/lecture.wav"
cp "$repo/tests/e2e/desktop/fixtures/flywheel.pdf" "$work/vault/books/flywheel.pdf"

# The home, config and cache folders are the run's own. On mock models the host hands each
# dependency a plugin declares as an empty placeholder, so nothing is fetched.
export HOME="$work" XDG_CONFIG_HOME="$work/config" XDG_CACHE_HOME="$work/cache"
export NUMEN_DEBUG_MOCK_ML=true NUMEN_PLUGINS_PATH="$repo/plugins"
export NO_PROXY=127.0.0.1

# The address the import fetches, served by a local stand-in through the proxy. The stand-in picks its
# port and prints it to the pipe once it listens, so no command starts before it accepts connections.
mkfifo "$work/pages-port"
node -e '
const http = require("node:http"), fs = require("node:fs")
http.createServer((req, res) => {
  if (new URL(req.url, "http://" + req.headers.host).hostname !== "numen.dev") return res.writeHead(404).end()
  res.writeHead(200, { "content-type": "text/html; charset=utf-8" }).end(fs.readFileSync(process.argv[1]))
}).listen(0, "127.0.0.1", function () { console.log(this.address().port) })
' "$repo/tests/e2e/desktop/fixtures/article.html" >"$work/pages-port" &
pages=$!
trap 'kill $pages 2>/dev/null; rm -rf "$work"' EXIT
read -r pages_port <"$work/pages-port" || { echo "FAIL: the page stand-in did not start"; exit 1; }
export HTTP_PROXY="http://127.0.0.1:$pages_port"

cli() { "$work/bin/numen-cli" --registry "$work/vaults.json" --index "$work/index.db" "$@"; }

# expect runs a command and fails unless its output holds the text given.
expect() {
	want=$1
	shift
	echo "\$ numen-cli $*"
	out=$(cli "$@" 2>&1) || { echo "$out"; exit 1; }
	echo "$out" | grep -v engines-embeddings
	case $out in
	*"$want"*) ;;
	*) echo "FAIL: numen-cli $* did not say: $want" && exit 1 ;;
	esac
}

cli vault add "$work/vault" --name talks >/dev/null
expect "numen-cli app:file.createText <vault> <file>" help
expect "transcribing talks/lecture.wav" app:file.createText talks talks/lecture.wav --plugin md.numen.engines.transcription
expect "recognizing books/flywheel.pdf" app:file.createText talks books/flywheel.pdf --plugin md.numen.engines.ocr
expect "http---numen.dev-.md" link.import talks --address http://numen.dev/
expect "Fetching the text of http---numen.dev-.md" app:file.createText talks http---numen.dev-.md --plugin md.numen.tools.media.importer
expect "proofread 1 lines of talks/lecture.wav" proofreading.create talks talks/lecture.wav
expect "3 sources: 3 read" scan talks
expect "Mock transcribed text for automated test." search talks "transcribed text"
expect "a flywheel keeps it in a rotor" search talks flywheel
expect "A tidal mill stored seawater" search talks tidal
echo "ok"
