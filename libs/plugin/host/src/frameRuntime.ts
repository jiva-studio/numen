/** The part of the runtime of the desktop shell the pages use, under the names the shell gives it. */
interface FrameRuntime {
  readonly Events?: {
    readonly On: (name: string, handler: (event: { data: unknown }) => void) => () => void
  }
  readonly Window?: {
    readonly Focus?: () => Promise<void>
    readonly Minimise?: () => Promise<void>
    readonly ToggleMaximise?: () => Promise<void>
    readonly Close?: () => Promise<void>
    readonly IsMaximised?: () => Promise<boolean>
    readonly IsFullscreen?: () => Promise<boolean>
  }
  readonly System?: {
    readonly Environment?: () => Promise<{
      readonly OS: string
      readonly OSInfo?: { readonly Version?: string }
    }>
  }
  readonly Browser?: { readonly OpenURL?: (href: string) => void | Promise<void> }
}

/** Loads the runtime module; resolves to undefined where the page is not served by the desktop shell. */
export type FrameRuntimeLoader = () => Promise<FrameRuntime | undefined>

interface FileDrop {
  readonly target: string
  readonly x: number
  readonly y: number
  readonly paths: readonly string[]
}

function isFileDrop(value: unknown): value is FileDrop {
  if (!value || typeof value !== 'object') return false
  const drop = value as Partial<FileDrop>
  return (
    typeof drop.target === 'string' &&
    Number.isFinite(drop.x) &&
    Number.isFinite(drop.y) &&
    Array.isArray(drop.paths) &&
    drop.paths.every((path) => typeof path === 'string')
  )
}

export async function watchFileDrops(load: FrameRuntimeLoader): Promise<void> {
  const runtime = await load()
  runtime?.Events?.On('numen:files-dropped', ({ data }) => {
    if (!isFileDrop(data)) return
    const targets = document.querySelectorAll('[data-file-drop-id]')
    const target = Array.from(targets).find(
      (item) => item.getAttribute('data-file-drop-id') === data.target,
    )
    target?.dispatchEvent(new CustomEvent('numen:files-dropped', { detail: data }))
  })
}

const RUNTIME_PATH = '/wails/runtime.js'

/** A loader that imports the runtime module once and gives the same promise on every call. */
export function createFrameRuntimeLoader(): FrameRuntimeLoader {
  let runtime: Promise<FrameRuntime | undefined> | undefined
  // Stryker disable next-line all: dynamic import of /wails/runtime.js is only resolvable in the Wails webview
  return () => {
    // A path built at run time is left to the webview, not resolved by the bundler.
    runtime ??= import(/* @vite-ignore */ new URL(RUNTIME_PATH, window.location.href).href).then(
      (loaded: FrameRuntime) => loaded,
      () => undefined,
    )
    return runtime
  }
}

/**
 * Opens an address in the system browser through the runtime, and in a new browsing context where the
 * page has none. The caller decides which schemes it opens. A failure of the runtime to open the
 * address rejects the returned promise.
 */
export async function openExternalUrl(href: string, load: FrameRuntimeLoader): Promise<void> {
  const open = (await load())?.Browser?.OpenURL
  if (open) {
    await open(href)
    return
  }
  window.open(href, '_blank')
}

/** Adapts the shell controls and platform queries used by the window chrome. */
export function createWindowFrameControls(load: FrameRuntimeLoader) {
  const runtime = load()
  return {
    async getEnvironment() {
      const environment = await (await runtime)?.System?.Environment?.()
      const os = environment?.OS
      const platform: 'darwin' | 'linux' | 'windows' =
        os === 'darwin' || os === 'linux' ? os : 'windows'
      return { platform, version: environment?.OSInfo?.Version }
    },
    isMaximized: async () => (await (await runtime)?.Window?.IsMaximised?.()) ?? false,
    isFullscreen: async () => (await (await runtime)?.Window?.IsFullscreen?.()) ?? false,
    minimize: async () => {
      await (await runtime)?.Window?.Minimise?.()
    },
    toggleMaximize: async () => {
      await (await runtime)?.Window?.ToggleMaximise?.()
    },
    close: async () => {
      await (await runtime)?.Window?.Close?.()
    },
  }
}
