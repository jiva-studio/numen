/** The usage of the allowance in the stories and tests, read through the real client from a plugin service in memory. */
import { createUsageApi, type Usage } from '@/entities/usage'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch, PluginRefusal } from '@/shared/testing/pluginFetch'

/** The answer of Numen Compute on a phone without an identity. */
export const NO_IDENTITY = new PluginRefusal(
  'failed_precondition',
  'This device has no identity.',
  412,
)

/** The read of the usage `getUsage` gives, or a failed one while it gives none, and how many times it was asked for. */
export function createStoryUsage(getUsage: () => Usage | undefined = () => undefined) {
  const plugin = createPluginFetch({ GetUsage: () => getUsage() ?? NO_IDENTITY })
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  return {
    api: createUsageApi(plugins, 'test.compute.service'),
    countReads: (): number => plugin.requests.length,
  }
}
