import { computed, onScopeDispose, watch, type ComputedRef, type Ref } from 'vue'
import { getAgentIcon, getAgentTap, getAgentTone, hasWords, type AgentState } from '../lib/agent'

/** What a message field holds and what it tells its caller. */
export interface MessageFieldPorts {
  readonly text: Ref<string>
  readonly isOpen: Ref<boolean>
  readonly isPinned: () => boolean
  readonly isRecording: () => boolean
  readonly send: (text: string) => void
  readonly record: (step: 'start' | 'stop') => void
}

/** The state of a message field and the tap of its agent button. */
export interface MessageField {
  readonly onTap: () => void
  readonly state: ComputedRef<AgentState>
  readonly icon: ComputedRef<ReturnType<typeof getAgentIcon>>
  readonly tone: ComputedRef<ReturnType<typeof getAgentTone>>
  readonly close: () => void
  readonly clear: () => void
}

/**
 * The meaning of each tap of the agent button. It opens the field; in an open,
 * empty field it starts a dictation, and while one runs it stops it; with text
 * in the field it sends the text. The caller owns the dictation: it says
 * whether one runs and writes the recognized words into the text. A pinned
 * field is never closed. Closing keeps the text as a draft; only clearing it
 * or sending it empties the field. A field that closes or is removed while a
 * dictation runs stops the dictation.
 */
export function useMessageField(ports: MessageFieldPorts): MessageField {
  const state = computed<AgentState>(() => ({
    isOpen: ports.isOpen.value || ports.isPinned(),
    isRecording: ports.isRecording(),
    hasText: hasWords(ports.text.value),
  }))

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

  return {
    onTap: () => {
      const tap = getAgentTap(state.value)
      if (tap === 'open') ports.isOpen.value = true
      else if (tap === 'send') sendText()
      else ports.record(tap)
    },
    state,
    icon: computed(() => getAgentIcon(state.value)),
    tone: computed(() => getAgentTone(state.value)),
    close,
    clear,
  }
}
