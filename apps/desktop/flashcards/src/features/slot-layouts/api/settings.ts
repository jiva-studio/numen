import { createStreamReader } from '@numen/core-client'
import type { SlotLayout } from '@numen/plugin-loader'
import type { WindowClients } from '@/shared/api/clients'

type SettingsService = WindowClients['settingsService']

const sleep = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms))

const isLayoutEntry = (value: unknown): boolean =>
  typeof value === 'object' &&
  value !== null &&
  typeof (value as { id?: unknown }).id === 'string' &&
  ['undefined', 'boolean'].includes(typeof (value as { hidden?: unknown }).hidden)

const isSlotLayout = (value: unknown): value is SlotLayout =>
  typeof value === 'object' &&
  value !== null &&
  !Array.isArray(value) &&
  Object.values(value).every((list) => Array.isArray(list) && list.every(isLayoutEntry))

/** The layout a stored value holds, or undefined when the value is no layout: a slot whose list has an entry without a string id. */
function readLayout(valueJson: string | undefined): SlotLayout | undefined {
  if (!valueJson) return undefined
  try {
    const value: unknown = JSON.parse(valueJson)
    return isSlotLayout(value) ? value : undefined
  } catch {
    return undefined
  }
}

async function readSlotLayouts(
  settings: SettingsService,
): Promise<ReadonlyMap<string, SlotLayout>> {
  const { plugins } = await settings.getSettings({})
  return new Map(
    plugins.flatMap((one) => {
      const layout = readLayout(one.settings.find((setting) => setting.type === 'slots')?.valueJson)
      return layout ? [[one.id, layout] as const] : []
    }),
  )
}

function createSettingsFollower(
  settings: SettingsService,
  refresh: () => Promise<void>,
  wait: (ms: number) => Promise<void> = sleep,
) {
  const abortController = new AbortController()
  let isOpen = true
  const follow = createStreamReader({ isOpen: () => isOpen, setLost: () => undefined, wait })
  return {
    start: () =>
      follow(() => settings.watchSettings({}, { signal: abortController.signal }), refresh),
    close: () => {
      isOpen = false
      abortController.abort()
    },
  }
}

/**
 * The layout of the slots each plugin draws, from its setting of the type slots; a plugin without one has
 * none. `follow` calls `refresh` for each batch of the stream of changes of the settings, the empty one it
 * opens with too, and follows the stream again after it was lost, until `close`.
 */
export interface SlotLayoutSource {
  readonly readLayouts: () => Promise<ReadonlyMap<string, SlotLayout>>
  readonly follow: (refresh: () => Promise<void>) => ReturnType<typeof createSettingsFollower>
}

/** The layouts of the settings of the window; `wait` is how long the follower waits before it follows again. */
export function createSlotLayoutSource(
  settings: SettingsService,
  wait?: (ms: number) => Promise<void>,
): SlotLayoutSource {
  return {
    readLayouts: () => readSlotLayouts(settings),
    follow: (refresh) => createSettingsFollower(settings, refresh, wait),
  }
}
