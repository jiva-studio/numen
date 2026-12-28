// Writes the models of the pinned TinyASR commit into manifest.json: the address, the SHA-256 and the size of every
// recognizer and of the speech detector. Run it after a change of native/tinyasr.pin:
//
//   node scripts/update-models.mjs <folder for the downloads>
//   npx prettier --write manifest.json
import { createHash } from 'node:crypto'
import { createReadStream, createWriteStream } from 'node:fs'
import { mkdir, readFile, rename, stat, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'

const DETECTOR = 'silero_vad.onnx'

const root = join(import.meta.dirname, '..')
const [folder] = process.argv.slice(2)
if (!folder) throw new Error('usage: node scripts/update-models.mjs <folder for the downloads>')

async function readJson(url) {
  const answer = await fetch(url, { headers: { 'User-Agent': 'update-models' } })
  if (!answer.ok) throw new Error(`${url}: ${answer.status}`)
  return answer.json()
}

async function download(url, path) {
  if (
    await stat(path).then(
      () => true,
      () => false,
    )
  )
    return
  const answer = await fetch(url)
  if (!answer.ok) throw new Error(`${url}: ${answer.status}`)
  await pipeline(Readable.fromWeb(answer.body), createWriteStream(`${path}.part`))
  await rename(`${path}.part`, path)
}

async function measure(stream) {
  const hash = createHash('sha256')
  let size = 0
  for await (const chunk of stream) {
    hash.update(chunk)
    size += chunk.length
  }
  return { sha256: hash.digest('hex'), size }
}

const [repository, commit] = (await readFile(join(root, 'native/tinyasr.pin'), 'utf8'))
  .trim()
  .split('\n')
const project = repository.replace('https://github.com/', '')
const listed = await readJson(
  `https://api.github.com/repos/${project}/contents/models?ref=${commit}`,
)
const names = listed
  .map(({ name }) => name)
  .filter((name) => name.endsWith('.tzf.gz') || name === `${DETECTOR}.gz`)
  .sort()

await mkdir(folder, { recursive: true })
const models = []
for (const name of names) {
  const url = `https://raw.githubusercontent.com/${project}/${commit}/models/${name}`
  const path = join(folder, name)
  await download(url, path)
  const { sha256, size } = await measure(createReadStream(path))
  const id = name.replace(/\.gz$/, '')
  const title =
    id === DETECTOR
      ? 'Silero VAD speech detector'
      : `TinyASR speech model ${id.replace(/\.tzf$/, '')}`
  models.push({
    id,
    kind: 'model',
    version: commit,
    sourceUrls: [url],
    checksumSha256: sha256,
    sizeBytes: size,
    metadata: { title },
  })
  console.log(`${name}: ${size} bytes`)
}
const manifestPath = join(root, 'manifest.json')
const manifest = JSON.parse(await readFile(manifestPath, 'utf8'))
manifest.dependencies = models
await writeFile(manifestPath, `${JSON.stringify(manifest, null, 2)}\n`)
