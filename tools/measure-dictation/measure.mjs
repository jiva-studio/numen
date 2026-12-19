// Plays 16 kHz mono, signed 16-bit little-endian PCM at microphone speed.
import { readFile } from 'node:fs/promises'
import { setTimeout as delay } from 'node:timers/promises'

const chunkTimeMs = 40
const chunkBytes = 1_280

function readOptions(args, env) {
  const [route, file, language, repeat = '3'] = args
  const rounds = Number(repeat)
  if (
    !['direct', 'compute'].includes(route) ||
    !file ||
    !language ||
    !/^[a-z]{2,3}(-[a-zA-Z0-9]+)*$/u.test(language) ||
    ['auto', 'multi'].includes(language) ||
    !Number.isSafeInteger(rounds) ||
    rounds < 1
  ) {
    throw new Error(
      'Usage: node tools/measure-dictation/measure.mjs <direct|compute> <input.pcm> <language-code> [rounds]',
    )
  }
  const isDirect = route === 'direct'
  const keyName = isDirect ? 'DEEPGRAM_API_KEY' : 'NUMEN_COMPUTE_TEST_TOKEN'
  const token = env[keyName]
  if (!token) throw new Error(`Set ${keyName} to a test credential.`)
  const origin = isDirect ? 'wss://api.deepgram.com' : 'wss://compute.numen.md'
  const authorization = isDirect ? `Token ${token}` : `Bearer ${token}`
  return { route, origin, authorization, file, language, rounds }
}

function createListenURL(origin, language) {
  const url = new URL('/v1/listen', origin)
  url.search = new URLSearchParams({
    model: 'nova-3',
    language,
    encoding: 'linear16',
    sample_rate: '16000',
    channels: '1',
    interim_results: 'true',
    smart_format: 'true',
    mip_opt_out: 'true',
    ...(language === 'multi' && { endpointing: '100' }),
  }).toString()
  return url
}

async function sendAudio(socket, pcm, phases) {
  phases.firstAudio = performance.now()
  for (let offset = 0; offset < pcm.length; offset += chunkBytes) {
    if (socket.readyState !== WebSocket.OPEN) return
    const bytes = pcm.subarray(offset, offset + chunkBytes)
    socket.send(bytes)
    const sentBytes = offset + bytes.length
    const target = phases.firstAudio + (sentBytes / chunkBytes) * chunkTimeMs
    await delay(Math.max(0, target - performance.now()))
  }
  if (socket.readyState === WebSocket.OPEN) {
    phases.endAudio = performance.now()
    socket.send('{"type":"CloseStream"}')
  }
}

function readResult(frame, phases, progress) {
  const now = performance.now()
  const text = frame.channel?.alternatives?.[0]?.transcript?.trim()
  if (!text) return
  phases.firstText ??= now
  if (frame.is_final) {
    phases.firstFinal ??= now
    phases.lastFinal = now
  }
  if (text !== progress.interim) {
    progress.updates++
    if (progress.lastUpdate !== undefined) {
      progress.largestGap = Math.max(progress.largestGap, now - progress.lastUpdate)
    }
    progress.lastUpdate = now
  }
  progress.interim = frame.is_final ? '' : text
}

function measureInterval(start, end) {
  return start === undefined || end === undefined ? null : Math.round(end - start)
}

function summarize(phases, progress) {
  const finalAfterRelease = phases.lastFinal >= phases.endAudio ? phases.lastFinal : undefined
  return {
    upgradeMs: measureInterval(phases.started, phases.open),
    openToAudioMs: measureInterval(phases.open, phases.firstAudio),
    audioToFirstTextMs: measureInterval(phases.firstAudio, phases.firstText),
    audioToFirstFinalMs: measureInterval(phases.firstAudio, phases.firstFinal),
    releaseToFinalMs: measureInterval(phases.endAudio, finalAfterRelease),
    releaseToCloseMs: measureInterval(phases.endAudio, phases.closed),
    updates: progress.updates,
    largestGapMs: progress.updates > 1 ? Math.round(progress.largestGap) : null,
  }
}

async function measure(options, pcm, language) {
  const phases = { started: performance.now() }
  const progress = { interim: '', updates: 0, largestGap: 0 }
  const socket = new WebSocket(createListenURL(options.origin, language), {
    headers: { Authorization: options.authorization },
  })
  let timedOut
  try {
    await new Promise((resolve, reject) => {
      timedOut = setTimeout(
        () => reject(new Error('Recognition timed out.')),
        pcm.length / 32 + 20_000,
      )
      socket.addEventListener(
        'open',
        () => {
          phases.open = performance.now()
          sendAudio(socket, pcm, phases).catch(reject)
        },
        { once: true },
      )
      socket.addEventListener('message', ({ data }) => {
        try {
          readResult(JSON.parse(data), phases, progress)
        } catch {
          reject(new Error('Recognition returned an unreadable response.'))
        }
      })
      socket.addEventListener('error', () => reject(new Error('Recognition connection failed.')), {
        once: true,
      })
      socket.addEventListener(
        'close',
        ({ code }) => {
          phases.closed = performance.now()
          if (code === 1000 && phases.endAudio !== undefined) resolve()
          else reject(new Error(`Recognition closed before completion (code ${code}).`))
        },
        { once: true },
      )
    })
    return summarize(phases, progress)
  } finally {
    clearTimeout(timedOut)
    if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)
      socket.close()
  }
}

async function run() {
  const options = readOptions(process.argv.slice(2), process.env)
  const pcm = await readFile(options.file)
  if (!pcm.length || pcm.length % 2 !== 0) throw new Error('PCM must contain whole 16-bit samples.')
  if (!globalThis.WebSocket) throw new Error('This benchmark requires Node.js 22 or later.')

  for (let round = 1; round <= options.rounds; round++) {
    const languages = round % 2 === 1 ? ['multi', options.language] : [options.language, 'multi']
    for (const language of languages) {
      const result = await measure(options, pcm, language)
      console.log(JSON.stringify({ route: options.route, round, language, ...result }))
    }
  }
}

try {
  await run()
} catch (error) {
  console.error(error instanceof Error ? error.message : 'Recognition benchmark failed.')
  process.exitCode = 1
}
