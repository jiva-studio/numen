/**
 * The settings of the plugins the settings screen lists: read once, and the write of a value. A failed write puts back
 * the value in force, the last one written or else the one read, and says why.
 */
import { reactive, ref, shallowRef } from 'vue'
import type { DeclaringPlugin, PluginSettingsApi, SettingValue } from '@/entities/plugin-settings'

export function usePluginSettings(api: PluginSettingsApi) {
  const plugins = shallowRef<readonly DeclaringPlugin[]>([])
  const changed = reactive<Record<string, SettingValue>>({})
  const written = new Map<string, SettingValue>()
  const problem = ref('')

  async function load(): Promise<void> {
    const read = await api.read()
    if (read.ok) plugins.value = read.value
    else problem.value = read.error
  }

  async function write(name: string, value: SettingValue): Promise<void> {
    changed[name] = value
    problem.value = ''
    const answer = await api.write(name, value)
    if (answer.ok) {
      written.set(name, value)
      return
    }
    const inForce = written.get(name)
    if (inForce === undefined) Reflect.deleteProperty(changed, name)
    else changed[name] = inForce
    problem.value = answer.error
  }

  return { plugins, changed, problem, load, write }
}
