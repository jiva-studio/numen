import { computed, type ComputedRef, type Ref } from 'vue'
import type { Timer } from '@/shared/api/timer'
import { getAgentIcon, getAgentTap, getAgentTone, hasWords, type AgentState } from '../lib/agent'
import { useHoldPress, type HoldPress } from './useHoldPress'

/** What a message field holds and what it tells its caller. */
export interface MessageFieldPorts {
  readonly text: Ref<string>
  readonly isOpen: Ref<boolean>
  readonly isPinned: () => boolean
  readonly hasDictationStatus?: () => boolean
  readonly timer: Timer
  readonly send: (text: string) => void
  readonly record: (step: 'start' | 'stop' | 'cancel') => void
}

/** The state of a message field and the press of its agent button. */
export interface MessageField {
  readonly press: HoldPress
  readonly state: ComputedRef<AgentState>
  readonly icon: ComputedRef<ReturnType<typeof getAgentIcon>>
  readonly tone: ComputedRef<ReturnType<typeof getAgentTone>>
  readonly close: () => void
  readonly clear: () => void
}

/**
 * The meaning of each press of the agent button. A tap opens the field, or
 * sends its text. A hold records into the field while the finger is down:
 * the caller writes the recognized words into the text, and a cancelled hold puts the
 * text back as it was. A kept hold with dictation feedback leaves the field
 * open for the final text. A pinned field is never closed. Closing keeps the
 * text as a draft; only clearing it or sending it empties the field.
 */
export function useMessageField(ports: MessageFieldPorts): MessageField {
  // Stryker disable next-line StringLiteral: a hold always sets the text before it ends, so the first value is never read
  let textBefore = ''
  // Stryker disable next-line BooleanLiteral: a hold always sets whether the field was open before it ends, so the first value is never read
  let wasOpen = false

  const closeIfEmpty = (): void => {
    if (!wasOpen && !hasWords(ports.text.value) && !ports.isPinned()) ports.isOpen.value = false
  }

  const press = useHoldPress(ports.timer, {
    onTap: () => {
      const tap = getAgentTap({
        isOpen: ports.isOpen.value || ports.isPinned(),
        // Stryker disable next-line BooleanLiteral: getAgentTap reads no recording, so the value passed changes nothing
        isRecording: false,
        hasText: hasWords(ports.text.value),
      })
      if (tap === 'open') {
        ports.isOpen.value = true
      } else if (tap === 'send') {
        ports.send(ports.text.value.trim())
        ports.text.value = ''
        if (!ports.isPinned()) ports.isOpen.value = false
      }
    },
    onHoldStart: () => {
      wasOpen = ports.isOpen.value
      textBefore = ports.text.value
      ports.isOpen.value = true
      ports.record('start')
    },
    onHoldEnd: (isKept) => {
      if (isKept) {
        ports.record('stop')
        if (ports.hasDictationStatus?.()) return
      } else {
        ports.record('cancel')
        ports.text.value = textBefore
      }
      closeIfEmpty()
    },
  })

  const state = computed<AgentState>(() => ({
    isOpen: ports.isOpen.value || ports.isPinned(),
    isRecording: press.isHeld.value,
    hasText: hasWords(ports.text.value),
  }))

  return {
    press,
    state,
    icon: computed(() => getAgentIcon(state.value)),
    tone: computed(() => getAgentTone(state.value)),
    close: () => {
      ports.isOpen.value = false
    },
    clear: () => {
      ports.text.value = ''
    },
  }
}
