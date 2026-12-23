/**
 * The settings of the plugins the settings screen lists: read by `load`, and the write of a value. A read that answers
 * replaces every value but one whose write still runs. A failed write puts back the value in force, the last one
 * written or else the one read, and says why. `isKnown` is false until the first read answered.
 */
import { reactive, ref, shallowRef } from 'vue'
import type { PluginSettingsApi } from '../api/pluginSettings'
import type { DeclaringPlugin, SettingValue } from '../lib/declaredSetting'

export function usePluginSettings(api: PluginSettingsApi) {
  const plugins = shallowRef<readonly DeclaringPlugin[]>([])
  const isKnown = ref(false)
  const changed = reactive<Record<string, SettingValue>>({})
  const confirmedValues = new Map<string, SettingValue>()
  const running = new Map<string, number>()
  const problem = ref('')

  async function load(): Promise<void> {
    const read = await api.read()
    if (!read.ok) {
      problem.value = read.error
      return
    }
    plugins.value = read.value
    isKnown.value = true
    for (const name of Object.keys(changed)) {
      if (!running.has(name)) Reflect.deleteProperty(changed, name)
    }
    confirmedValues.clear()
  }

  async function runWrite(name: string, value: SettingValue) {
    running.set(name, (running.get(name) ?? 0) + 1)
    const answer = await api.write(name, value)
    const remaining = (running.get(name) ?? 1) - 1
    if (remaining === 0) running.delete(name)
    else running.set(name, remaining)
    return answer
  }

  async function write(name: string, value: SettingValue): Promise<void> {
    changed[name] = value
    problem.value = ''
    const answer = await runWrite(name, value)
    if (answer.ok) {
      confirmedValues.set(name, value)
      return
    }
    const inForce = confirmedValues.get(name)
    if (inForce === undefined) Reflect.deleteProperty(changed, name)
    else changed[name] = inForce
    problem.value = answer.error
  }

  return { plugins, isKnown, changed, problem, load, write }
}

export type PluginSettingsState = ReturnType<typeof usePluginSettings>
