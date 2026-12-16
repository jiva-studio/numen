// `npm run dev`: the phone core on this computer (cmd/dev, built with numen_debug) and the page under Vite at
// http://localhost:5173, the one origin the core answers. The core runs in its own process group, since `go run` does
// not pass a signal on to the binary it runs; Ctrl+C stops Vite, then that group. A core restart is a restart of this
// command: the token is new on every start.
import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'

const PORT = 5173
const PAGE_ORIGIN = `http://localhost:${PORT}`
const UI = fileURLToPath(new URL('..', import.meta.url))
const APP = fileURLToPath(new URL('../..', import.meta.url))

const core = spawn('go', ['run', '-tags', 'numen_debug', './cmd/dev', '-origin', PAGE_ORIGIN], {
  cwd: APP,
  detached: true,
  stdio: ['pipe', 'pipe', 'inherit'],
})

let isStopping = false
/** @type {import('vite').ViteDevServer | undefined} */
let server

/** @param {unknown} error */
function reportFailure(error) {
  process.stderr.write(`dev: ${String(error)}\n`)
  process.exitCode = 1
}

core.on('exit', (code, signal) => {
  const isAsked = isStopping
  if (!isAsked) process.stderr.write(`dev: the core exited with ${String(code ?? signal)}\n`)
  const exit = () => process.exit(process.exitCode ?? (isAsked ? 0 : (code ?? 1)))
  stop().then(exit, (/** @type {unknown} */ error) => {
    reportFailure(error)
    exit()
  })
})

/** @returns {Promise<string>} */
function readCoreLine() {
  return new Promise((resolve) => {
    const lines = createInterface({ input: core.stdout })
    lines.once('line', resolve)
  })
}

function stopCore() {
  if (core.pid !== undefined && core.exitCode === null && core.signalCode === null) {
    try {
      process.kill(-core.pid, 'SIGTERM')
    } catch (error) {
      if (/** @type {NodeJS.ErrnoException} */ (error).code !== 'ESRCH') throw error
    }
  }
  core.stdin.end()
}

async function stop() {
  if (isStopping) return
  isStopping = true
  try {
    await server?.close()
  } finally {
    stopCore()
  }
}

for (const signal of /** @type {const} */ (['SIGINT', 'SIGTERM'])) {
  process.on(signal, () => {
    stop().catch(reportFailure)
  })
}

process.env.VITE_NUMEN_DEV_CORE = await readCoreLine()
try {
  server = await createServer({ root: UI, server: { host: 'localhost', port: PORT, strictPort: true } })
  server.httpServer?.on('close', () => {
    stop().catch(reportFailure)
  })
  await server.listen()
  server.printUrls()
} catch (error) {
  reportFailure(error)
  await stop()
}
