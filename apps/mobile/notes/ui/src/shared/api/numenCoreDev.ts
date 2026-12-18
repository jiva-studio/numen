/**
 * The NumenCore plugin in a desktop browser under `npm run dev`: the core the dev command started, whose JSON line
 * `scripts/dev.mjs` passes as `VITE_NUMEN_DEV_CORE`, and recovery words kept in the storage of the browser, keyed by
 * the folder of the dev core and read without any lock.
 */
import { WebPlugin } from '@capacitor/core'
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

function createNotRunningError(cause?: unknown): Error {
  return new Error('the dev core is not running: start the page with npm run dev', { cause })
}

const answer = <T>(read: () => T): Promise<T> => Promise.resolve().then(read)

function readDevCore(line: string | undefined): DevCore {
  let parsed: unknown
  try {
    parsed = JSON.parse(String(line))
  } catch (error) {
    throw createNotRunningError(error)
  }
  const { port, dir, token, syncService } = (parsed ?? {}) as Partial<
    Record<keyof DevCore, unknown>
  >
  if (
    typeof port !== 'number' ||
    typeof dir !== 'string' ||
    typeof token !== 'string' ||
    typeof syncService !== 'string'
  ) {
    throw createNotRunningError()
  }
  return { port, dir, token, syncService }
}

class DevMicrophone extends WebPlugin {
  openAudio(): Promise<never> {
    return Promise.reject(new Error('The development browser has no native microphone.'))
  }

  closeAudio(): Promise<void> {
    return Promise.resolve()
  }
}

/**
 * The NumenCore plugin over the dev core named by `coreLine`, the words in `storage` and the text in `clipboard`. Every
 * call answers with a promise, the way the native plugin does, and a failed read rejects it.
 */
export function createDevNumenCore(
  coreLine: string | undefined = import.meta.env.VITE_NUMEN_DEV_CORE,
  storage: Storage = localStorage,
  clipboard: Pick<Clipboard, 'writeText'> = navigator.clipboard,
): NumenCorePlugin {
  const getWordsKey = () => `numen-dev:recovery-words:${readDevCore(coreLine).dir}`
  const readWords = (): KeptWords | undefined => {
    const kept = storage.getItem(getWordsKey())
    return kept === null ? undefined : (JSON.parse(kept) as KeptWords)
  }
  const writeWords = (words: KeptWords) => storage.setItem(getWordsKey(), JSON.stringify(words))

  return Object.assign(new DevMicrophone(), {
    start: () => answer(() => readDevCore(coreLine)),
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
  } satisfies Omit<NumenCorePlugin, 'openAudio' | 'closeAudio' | 'addListener'>)
}
