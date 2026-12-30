/** The permission to send data to outside AI companies. Numen Compute keeps it on the phone and sends nothing without it. */
import { ref, type Ref } from 'vue'
import { asFailure, asValue, type Result } from '@numen/result'
import { getFailureText } from '@/shared/api/getFailureText'
import type { PluginCaller } from '@/shared/api/pluginService'
import { getModelReceiver, type ChosenModel } from '../lib/modelReceiver'

const STATES = ['undecided', 'allowed', 'off'] as const

export type AiPermissionState = (typeof STATES)[number]

/**
 * The permission, one for every place that asks for it. `state` is undefined until it was read, and
 * `policyUrl` is the page that names the companies.
 */
export interface AiPermissionApi {
  readonly state: Readonly<Ref<AiPermissionState | undefined>>
  readonly policyUrl: string
  load(): Promise<void>
  allow(): Promise<Result<undefined, string>>
  /** Turns the services off at once for the app, before the answer of the plugin. */
  disable(): Promise<Result<undefined, string>>
  /** Names who receives the chats and the notes with this model. */
  getReceiver(model: ChosenModel | undefined): string
}

export function createAiPermissionApi(
  plugins: PluginCaller,
  service: string,
  policyUrl: string,
): AiPermissionApi {
  const state = ref<AiPermissionState>()
  let revision = 0

  async function load(): Promise<void> {
    const own = (revision += 1)
    const answer = await plugins.call<Record<string, never>, { state: string }>(
      service,
      'GetPermission',
      {},
    )
    if (own !== revision || !answer.ok) return
    state.value = STATES.find((one) => one === answer.value.state)
  }

  async function setState(next: 'allowed' | 'off'): Promise<Result<undefined, string>> {
    revision += 1
    const answer = await plugins.call<{ state: string }, Record<string, never>>(service, 'SetPermission', {
      state: next,
    })
    if (!answer.ok) return asFailure(getFailureText(service, answer.error))
    state.value = next
    return asValue(undefined)
  }

  return {
    state,
    policyUrl,
    load,
    allow: () => setState('allowed'),
    disable: async () => {
      state.value = 'off'
      const answer = await setState('off')
      if (!answer.ok) await load()
      return answer
    },
    getReceiver: (model) => getModelReceiver(service, model),
  }
}
