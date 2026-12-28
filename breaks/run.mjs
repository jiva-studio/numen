// Applies one break at a time and records which unit tests fail. usage: node run.mjs breaks.json <shard> <shards>
import { readFileSync, writeFileSync } from 'node:fs'
import { spawnSync } from 'node:child_process'
const [file, shard, shards] = [process.argv[2], Number(process.argv[3]), Number(process.argv[4])]
const all = JSON.parse(readFileSync(file, 'utf8'))
const M = { S: 'plugins/numen-sync', L: 'libs/shared' }
const test = (mod, pkgs) => {
  const r = spawnSync('go', ['test', '-json', '-count=1', '-timeout=120s', ...pkgs], { cwd: M[mod], encoding: 'utf8', maxBuffer: 1 << 30 })
  const failed = new Set(), running = new Set(), out = []; let passed = 0, skipped = 0
  for (const l of r.stdout.split('\n')) { let e; try { e = JSON.parse(l) } catch { if (l) out.push(l); continue }
    if (e.Action === 'build-output' || (!e.Test && e.Action === 'output' && /build failed|panic/.test(e.Output))) out.push(e.Output.trim())
    if (!e.Test) continue
    if (e.Action === 'run') running.add(e.Test)
    if (['pass', 'fail', 'skip'].includes(e.Action)) running.delete(e.Test)
    if (e.Action === 'fail') failed.add(e.Test); if (e.Action === 'pass') passed++; if (e.Action === 'skip') skipped++ }
  return { status: r.status, failed: [...failed], running: [...running].slice(0, 5), passed, skipped, out: [...out, r.stderr].join('\n').slice(0, 800) }
}
if (shard === 0) for (const m of Object.keys(M)) { const p = [...new Set(all.filter((b) => (b.mod ?? 'S') === m).flatMap((b) => b.pkgs))]; if (!p.length) continue
  const r = test(m, p); console.log(`BASELINE ${m} status=${r.status} passed=${r.passed} skipped=${r.skipped} failed=${r.failed} ${r.status ? r.out : ''}`) }
for (const [i, b] of all.entries()) { if (i % shards !== shard) continue
  const mod = b.mod ?? 'S', path = `${M[mod]}/${b.file}`, src = readFileSync(path, 'utf8'), n = src.split(b.find).length - 1
  if (n !== 1) { console.log(`BADFIND ${b.id} matches=${n}`); continue }
  writeFileSync(path, src.replace(b.find, () => b.put)); const r = test(mod, b.pkgs); writeFileSync(path, src)
  const kind = r.status === 0 ? 'SURVIVED' : r.failed.length || r.running.length ? 'CAUGHT' : 'NOBUILD'
  console.log(`${kind} ${b.id} | ${b.rule} | failed: ${r.failed.filter((t) => !r.failed.some((o) => o.startsWith(t + '/'))).slice(0, 40).join(', ')} | n=${r.failed.length} running: ${r.failed.length ? '' : r.running.join(', ')} ${kind === 'NOBUILD' ? r.out : ''}`) }
