import { computed, onScopeDispose, watch, type ComputedRef, type Ref } from 'vue'
import type { Timer } from '@/shared/api/timer'
import {
  getAgentIcon,
  getAgentTap,
  getAgentTone,
  hasWords,
  isDictationLocked,
  isTapLocked,
  type AgentLock,
  type AgentState,
  type AgentTap,
} from '../lib/agent'
import { useHoldPress, type HoldPress } from './useHoldPress'

/** What a message field holds and what it tells its caller. */
export interface MessageFieldPorts {
  readonly text: Ref<string>
  readonly isOpen: Ref<boolean>
  readonly isPinned: () => boolean
  readonly isRecording: () => boolean
  readonly isFinishing: () => boolean
  readonly getLock: () => AgentLock
  readonly timer: Timer
  readonly send: (text: string) => void
  readonly record: (step: 'start' | 'stop') => void
  readonly reportLocked: (tap: AgentTap) => void
}

/** The state of a message field and the presses of its agent button and of the microphone beside it. */
export interface MessageField {
  readonly agentPress: HoldPress
  readonly microphonePress: HoldPress
  readonly state: ComputedRef<AgentState>
  readonly icon: ComputedRef<ReturnType<typeof getAgentIcon>>
  readonly tone: ComputedRef<ReturnType<typeof getAgentTone>>
  readonly isFinishing: ComputedRef<boolean>
  readonly close: () => void
  readonly clear: () => void
}

/**
 * The meaning of each press of the agent button. A tap opens the field; in an
 * open, empty field it starts a dictation, and while one runs it stops it; with
 * text in the field it sends the text. A finger held where a tap opens the field
 * or starts a dictation dictates while it is down, and leaves the field open.
 * The microphone beside the agent button starts a dictation in the same two
 * ways. A press the lock keeps from its action changes nothing and is reported. The caller owns the dictation: it reports a running one and writes the
 * recognized words into the text. A pinned field is never closed. Closing keeps
 * the text as a draft; only clearing it or sending it empties the field. A
 * field that closes or is removed while a dictation runs stops the dictation.
 */
export function useMessageField(ports: MessageFieldPorts): MessageField {
  const state = computed<AgentState>(() => ({
    isOpen: ports.isOpen.value || ports.isPinned(),
    isRecording: ports.isRecording(),
    hasText: hasWords(ports.text.value),
  }))

  const isFinishing = computed(ports.isFinishing)

  const stopDictation = (): void => {
    if (ports.isRecording()) ports.record('stop')
  }

  watch(
    () => state.value.isOpen,
    (isOpen) => {
      if (!isOpen) stopDictation()
    },
  )
  onScopeDispose(() => {
    if (state.value.isOpen) stopDictation()
  })

  const close = (): void => {
    ports.isOpen.value = false
  }

  const clear = (): void => {
    ports.text.value = ''
  }

  const sendText = (): void => {
    ports.send(ports.text.value.trim())
    clear()
    if (!ports.isPinned()) close()
  }

  const startDictation = (): void => {
    if (isDictationLocked(ports.getLock())) return ports.reportLocked('start')
    if (!state.value.isOpen) ports.isOpen.value = true
    ports.record('start')
  }

  const agentPress = useHoldPress(ports.timer, {
    canHold: () => !isFinishing.value && ['open', 'start'].includes(getAgentTap(state.value)),
    onTap: () => {
      const tap = getAgentTap(state.value)
      if (isTapLocked(ports.getLock(), tap)) ports.reportLocked(tap)
      else if (tap === 'open') ports.isOpen.value = true
      else if (tap === 'send') sendText()
      else ports.record(tap)
    },
    onHoldStart: startDictation,
    onHoldEnd: stopDictation,
  })

  const microphonePress = useHoldPress(ports.timer, {
    canHold: () => state.value.isOpen && !state.value.isRecording && !isFinishing.value,
    onTap: startDictation,
    onHoldStart: startDictation,
    onHoldEnd: stopDictation,
  })

  return {
    agentPress,
    microphonePress,
    state,
    icon: computed(() => getAgentIcon(state.value)),
    tone: computed(() => getAgentTone(state.value)),
    isFinishing,
    close,
    clear,
  }
}
