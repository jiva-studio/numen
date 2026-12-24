/** The health items of the plugins in the stories and tests, read through the real client from a core in memory. */
import { createCoreTransport } from '@numen/core-client/testing'
import { createPluginHealthApi } from '@/entities/plugin-health'

/** A health item of the core in memory; with no severity it reads as an error. */
export interface StoryHealthItem {
  readonly pluginId: string
  readonly key: string
  readonly text: string
  readonly severity?: number
}

/** The health of a phone whose plugins say what the items do. */
export function createStoryHealth(items: readonly StoryHealthItem[]) {
  return createPluginHealthApi(
    createCoreTransport({
      pluginHealth: {
        watchHealth: async function* (_request, context) {
          yield { items: [...items] }
          await new Promise((resolve) => context.signal.addEventListener('abort', resolve))
        },
      },
    }),
  )
}
