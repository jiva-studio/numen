/** The permission of the AI services in the stories and tests, read through the real client from a plugin in memory. */
import { reportFailure, runInBackground } from '@numen/ui'
import { createAiPermissionApi, type AiPermissionState } from '@/entities/ai-permission'
import { createPluginCaller } from '@/shared/api/pluginService'
import { createPluginFetch } from '@/shared/testing/pluginFetch'

/** The answers of Numen Compute, which keeps the permission from `initial` on. */
export function createPermissionAnswers(initial: AiPermissionState = 'allowed') {
  let state: string = initial
  return {
    GetPermission: () => ({ state }),
    SetPermission: (body: unknown) => {
      state = (body as { readonly state: string }).state
      return {}
    },
  }
}

/** The page that names the AI companies. */
export const POLICY_URL = 'https://example.com/compute/privacy'

export function createStoryAiPermission(initial?: AiPermissionState) {
  const plugin = createPluginFetch(createPermissionAnswers(initial))
  const plugins = createPluginCaller('http://127.0.0.1:41234', 't0ken', plugin.fetch)
  const permission = createAiPermissionApi(plugins, 'test.compute.service', POLICY_URL)
  runInBackground(permission.load(), reportFailure)
  return permission
}
