import { onScopeDispose } from 'vue'
import type { PluginHealthApi } from '../api/health'

/** The last known health items of the plugins as lines, followed until the scope is disposed. */
export function usePluginHealth(api: PluginHealthApi) {
  onScopeDispose(api.followHealthLines())
  return { lines: api.known, cleared: api.cleared }
}
