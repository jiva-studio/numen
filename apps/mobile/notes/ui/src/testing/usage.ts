/** The usage of the allowance in the stories and tests, read through the real client from a plugin service in memory. */
import { asValue } from '@numen/result'
import { createUsageApi, type Usage } from '@/entities/usage'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'

/** The answer of Numen Compute on a phone without an identity. */
export const NO_IDENTITY = new PluginRefusal(
  'failed_precondition',
  'This device has no identity.',
  412,
)

/** The time on the phone of the stories and tests, before the allowance resets. */
export const getStoryNow = (): number => Date.parse('2026-12-23T12:00:00Z')

const IDENTITY = { accountFingerprint: '8E41 C07A 5D92 3B16 F0A4 27CE 61D8 9B03' }

/**
 * The read of the usage `getUsage` gives, or a failed one on a phone without an identity while it gives none, and how
 * many times it was asked for.
 */
export function createStoryUsage(getUsage: () => Usage | undefined = () => undefined) {
  const plugin = createPluginFetch({ GetUsage: () => getUsage() ?? NO_IDENTITY })
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  return {
    api: createUsageApi(plugins, 'test.compute.service', {
      storage: createMemoryStorage(),
      identity: {
        getIdentity: () =>
          Promise.resolve(asValue(getUsage() === undefined ? undefined : IDENTITY)),
      },
      getNow: getStoryNow,
    }),
    countReads: (): number => plugin.requests.length,
  }
}
