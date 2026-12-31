import { computed, ref, watch, type Ref } from 'vue'
import { reportFailure, runInBackground } from '@numen/ui'
import type { Result } from '@numen/result'
import type { AgentLock, AgentTap } from '@numen/mobile-ui'
import type { AiPermissionApi, AiPermissionState } from '@/entities/ai-permission'
import { createFailureReporter, type ActionFailure } from '@/shared/lib/actionFailure'
import { t } from '@/shared/lib/t'

type ChosenModel = NonNullable<Parameters<AiPermissionApi['getReceiver']>[0]>

/** A tap of the person that waits for the permission. */
type WaitingTap = Exclude<AgentTap, 'stop'>

/**
 * What the question works with. `getPlace` names what is on the screen, and `isFieldPinned` says that the message field is
 * open for good. `getRefusedDictation` gives a new object for each dictation that needs the permission, and
 * `isMicrophoneUndecided` says that the system has not asked for the microphone yet.
 */
interface AiPermissionOptions {
  readonly api: AiPermissionApi
  readonly message: Ref<string>
  readonly isComposing: Ref<boolean>
  readonly getPlace: () => string
  readonly isFieldPinned: () => boolean
  readonly getRefusedDictation: () => object | null | undefined
  readonly isMicrophoneUndecided: (() => Promise<boolean>) | undefined
  readonly getModel: () => Promise<Result<ChosenModel, string>>
  readonly send: (text: string) => void
  readonly startDictation: () => void
  readonly stopAnswers: () => void
  readonly onFailure: (failure: ActionFailure) => void
}

function getLock(state: AiPermissionState | undefined): AgentLock {
  if (state === 'allowed') return 'none'
  return state === 'off' ? 'all' : 'send'
}

/**
 * The question for the permission to send data to AI companies. The tap that needs it waits while the
 * card is open: "Allow" carries it out, and "Not now" turns the services off, after which each tap on the agent button
 * asks again. Another place on the screen closes the card with nothing decided, and the text stays in the field.
 * `hasMicrophonePrompt` says that the system asks for the microphone once "Allow" starts the waiting dictation.
 */
export function useAiPermission(options: AiPermissionOptions) {
  const { api, message, isComposing } = options
  const report = createFailureReporter(options.onFailure)
  const waiting = ref<WaitingTap>()
  const hasMicrophonePrompt = ref(false)
  const receiver = ref(api.getReceiver(undefined))

  async function readReceiver(): Promise<void> {
    const model = await options.getModel()
    if (model.ok) receiver.value = api.getReceiver(model.value)
  }

  async function ask(tap: WaitingTap): Promise<void> {
    if (api.state.value === undefined) await api.load()
    if (api.state.value === 'allowed') return carryOut(tap)
    hasMicrophonePrompt.value = tap === 'start' && (await options.isMicrophoneUndecided?.()) === true
    waiting.value = tap
    await readReceiver()
  }

  function carryOut(tap: WaitingTap): void {
    if (tap !== 'send') {
      if (!options.isFieldPinned()) isComposing.value = true
      if (tap === 'start') options.startDictation()
      return
    }
    const text = message.value.trim()
    isComposing.value = false
    if (text === '') return
    message.value = ''
    options.send(text)
  }

  async function allow(): Promise<void> {
    const tap = waiting.value
    if (tap === undefined) return
    waiting.value = undefined
    const answer = await api.allow()
    if (answer.ok) return carryOut(tap)
    report(t('settings.aiServices'), answer.error)
    waiting.value = tap
  }

  async function refuse(): Promise<void> {
    waiting.value = undefined
    const answer = await api.disable()
    if (!answer.ok) report(t('settings.aiServices'), answer.error)
  }

  function dismiss(): void {
    waiting.value = undefined
  }

  watch(options.getPlace, dismiss)
  watch(options.getRefusedDictation, (refused) => {
    if (refused) runInBackground(ask('start'), reportFailure)
  })
  watch(api.state, (state) => {
    if (state === 'off') options.stopAnswers()
  })

  return {
    shown: computed(() => ({
      isAsking: waiting.value !== undefined,
      lock: getLock(api.state.value),
      receiver: receiver.value,
      hasMicrophonePrompt: hasMicrophonePrompt.value,
    })),
    ask: (tap: AgentTap): void => {
      if (tap !== 'stop') runInBackground(ask(tap), reportFailure)
    },
    dismiss,
    allow: (): void => runInBackground(allow(), reportFailure),
    refuse: (): void => runInBackground(refuse(), reportFailure),
  }
}
