/**
 * The settings of the plugins the settings screen lists: read by `load`, and the write of a value. A read that answers
 * replaces every value but one whose write still runs. The writes of one setting run one at a time, in the order they
 * were made. When the newest one fails, it puts back the value in force, the last one written or else the one read, and
 * returns why; an earlier one that fails changes nothing. `problem` is why the last read failed. `isKnown` is false until the first read answered.
 */
import { reactive, ref, shallowRef } from 'vue'
import { asValue, type Result } from '@numen/result'
import type { PluginSettingsApi } from '../api/pluginSettings'
import type { DeclaringPlugin, SettingValue } from '../lib/declaredSetting'

export function usePluginSettings(api: PluginSettingsApi) {
  const plugins = shallowRef<readonly DeclaringPlugin[]>([])
  const isKnown = ref(false)
  const changed = reactive<Record<string, SettingValue>>({})
  const confirmedValues = new Map<string, SettingValue>()
  const newestWrites = new Map<string, Promise<Result<undefined, string>>>()
  const problem = ref('')

  async function load(): Promise<void> {
    const read = await api.read()
    if (!read.ok) {
      problem.value = read.error
      return
    }
    problem.value = ''
    plugins.value = read.value
    isKnown.value = true
    for (const name of Object.keys(changed)) {
      if (!newestWrites.has(name)) Reflect.deleteProperty(changed, name)
    }
    confirmedValues.clear()
  }

  async function queueWrite(
    earlier: Promise<unknown> | undefined,
    name: string,
    value: SettingValue,
  ): Promise<Result<undefined, string>> {
    if (earlier !== undefined) await earlier
    return api.write(name, value)
  }

  /** Fails with why the value was put back; a write that a newer one follows does not fail. */
  async function write(name: string, value: SettingValue): Promise<Result<undefined, string>> {
    changed[name] = value
    const current = queueWrite(newestWrites.get(name), name, value)
    newestWrites.set(name, current)
    const answer = await current
    const isNewest = newestWrites.get(name) === current
    if (isNewest) newestWrites.delete(name)
    if (answer.ok) {
      confirmedValues.set(name, value)
      return answer
    }
    if (!isNewest) return asValue(undefined)
    const inForce = confirmedValues.get(name)
    if (inForce === undefined) Reflect.deleteProperty(changed, name)
    else changed[name] = inForce
    return answer
  }

  return { plugins, isKnown, changed, problem, load, write }
}

export type PluginSettingsState = ReturnType<typeof usePluginSettings>
