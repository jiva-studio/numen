/**
 * The NumenCore plugin in a desktop browser under `npm run dev`: the core the dev command started, whose JSON line
 * `scripts/dev.mjs` passes as `VITE_NUMEN_DEV_CORE`, and recovery words kept in the storage of the browser, keyed by
 * the folder of the dev core and read without any lock.
 */
import type { NumenCorePlugin } from './numenCore'

interface DevCore {
  readonly port: number
  readonly dir: string
  readonly token: string
  readonly syncService: string
}

interface KeptWords {
  readonly words: string[]
  readonly isSaved: boolean
}

const NOT_RUNNING = 'the dev core is not running: start the page with npm run dev'

/** The value of `read`, or its error, as a promise, the way the native plugin answers. */
const answer = <T>(read: () => T): Promise<T> => Promise.resolve().then(read)

function readDevCore(line: string | undefined): DevCore {
  let parsed: unknown
  try {
    parsed = JSON.parse(line ?? '')
  } catch {
    throw new Error(NOT_RUNNING)
  }
  const { port, dir, token, syncService } = (parsed ?? {}) as Partial<Record<keyof DevCore, unknown>>
  if (
    typeof port !== 'number' ||
    typeof dir !== 'string' ||
    typeof token !== 'string' ||
    typeof syncService !== 'string'
  ) {
    throw new Error(NOT_RUNNING)
  }
  return { port, dir, token, syncService }
}

/** The NumenCore plugin over the dev core named in `env`, the words in `storage` and the text in `clipboard`. */
export function createDevNumenCore(
  env: ImportMetaEnv & { readonly VITE_NUMEN_DEV_CORE?: string } = import.meta.env,
  storage: Storage = localStorage,
  clipboard: Pick<Clipboard, 'writeText'> = navigator.clipboard,
): NumenCorePlugin {
  const getWordsKey = () => `numen-dev:recovery-words:${readDevCore(env.VITE_NUMEN_DEV_CORE).dir}`
  const readWords = (): KeptWords | undefined => {
    const kept = storage.getItem(getWordsKey())
    return kept === null ? undefined : (JSON.parse(kept) as KeptWords)
  }
  const writeWords = (words: KeptWords) => storage.setItem(getWordsKey(), JSON.stringify(words))

  return {
    start: () => answer(() => readDevCore(env.VITE_NUMEN_DEV_CORE)),
    saveRecoveryWords: ({ words, isSaved }) => answer(() => writeWords({ words, isSaved })),
    markRecoveryWordsSaved: () =>
      answer(() => {
        const kept = readWords()
        if (kept !== undefined) writeWords({ ...kept, isSaved: true })
      }),
    getRecoveryWordsState: () =>
      answer(() => {
        const kept = readWords()
        return { isKept: kept !== undefined, isSaved: kept?.isSaved ?? false }
      }),
    readRecoveryWords: () =>
      answer(() => {
        const kept = readWords()
        if (kept === undefined) throw new Error('the phone keeps no recovery words')
        return { words: kept.words }
      }),
    shareText: ({ text }) => clipboard.writeText(text),
    copySensitiveText: ({ text }) => clipboard.writeText(text),
  }
}
