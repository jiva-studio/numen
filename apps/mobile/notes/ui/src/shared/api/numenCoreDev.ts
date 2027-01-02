/**
 * The NumenCore plugin in a desktop browser under `npm run dev`: the core the dev command started, whose JSON line
 * `scripts/dev.mjs` passes as `VITE_NUMEN_DEV_CORE`, a screen lock that a desktop browser does not have, and the
 * clipboard for shared text.
 */
import { WebPlugin, type PermissionState } from '@capacitor/core'
import type { NumenCorePlugin } from './numenCore'

interface DevCore {
  readonly port: number
  readonly dir: string
  readonly token: string
  readonly syncService: string
  readonly accountService: string
  readonly computeService: string
  readonly chatHistoryService: string
  readonly termsUrl: string
  readonly privacyUrl: string
  readonly computePrivacyUrl: string
  readonly subscriptionsUrl: string
  readonly appVersion: string
}

function createNotRunningError(cause?: unknown): Error {
  return new Error('the dev core is not running: start the page with npm run dev', { cause })
}

const answer = <T>(read: () => T): Promise<T> => Promise.resolve().then(read)

const TEXTS = [
  'dir',
  'token',
  'syncService',
  'accountService',
  'computeService',
  'chatHistoryService',
  'termsUrl',
  'privacyUrl',
  'computePrivacyUrl',
  'subscriptionsUrl',
  'appVersion',
] as const satisfies readonly (keyof DevCore)[]

function isDevCore(value: unknown): value is DevCore {
  const fields = (value ?? {}) as Partial<Record<keyof DevCore, unknown>>
  return typeof fields.port === 'number' && TEXTS.every((name) => typeof fields[name] === 'string')
}

function readDevCore(line: string | undefined): DevCore {
  let parsed: unknown
  try {
    parsed = JSON.parse(String(line))
  } catch (error) {
    throw createNotRunningError(error)
  }
  if (!isDevCore(parsed)) throw createNotRunningError()
  return parsed
}

class DevMicrophone extends WebPlugin {
  checkPermissions(): Promise<{ microphone: PermissionState }> {
    return Promise.resolve({ microphone: 'prompt' })
  }

  openAudio(): Promise<never> {
    return Promise.reject(new Error('The development browser has no native microphone.'))
  }

  closeAudio(): Promise<void> {
    return Promise.resolve()
  }
}

/**
 * The NumenCore plugin over the dev core named by `coreLine` and the text in `clipboard`. Every call answers with a
 * promise, the way the native plugin does, and a failed read rejects it.
 */
export function createDevNumenCore(
  coreLine: string | undefined = import.meta.env.VITE_NUMEN_DEV_CORE,
  clipboard: Pick<Clipboard, 'writeText'> = navigator.clipboard,
): NumenCorePlugin {
  return Object.assign(new DevMicrophone(), {
    start: () => answer(() => readDevCore(coreLine)),
    checkScreenLock: () => answer(() => undefined),
    shareText: ({ text }) => clipboard.writeText(text),
    copyText: ({ text }) => clipboard.writeText(text),
    copySensitiveText: ({ text }) => clipboard.writeText(text),
    moveToBackground: () => answer(() => undefined),
    setDarkMode: () => answer(() => undefined),
    openFile: () =>
      Promise.reject(new Error('The development browser opens no file in another app.')),
  } satisfies Omit<NumenCorePlugin, 'checkPermissions' | 'openAudio' | 'closeAudio' | 'addListener'>)
}
