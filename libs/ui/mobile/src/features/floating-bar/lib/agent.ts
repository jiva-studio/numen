/** The icon the agent button shows: the chat mark at rest, a microphone, a stop mark, or an arrow to send. */
export type AgentIcon = 'chat' | 'microphone' | 'stop' | 'send'

/** What the agent button is filled with: glass at rest, the accent in a message field, the alarm while recording. */
export type AgentTone = 'glass' | 'accent' | 'alarm'

/** The state the agent button is drawn from. */
export interface AgentState {
  readonly isOpen: boolean
  readonly isRecording: boolean
  readonly hasText: boolean
}

/** What a tap on the agent button does: open the message field, start or stop a dictation, or send the text. */
export type AgentTap = 'open' | 'start' | 'stop' | 'send'

/**
 * What a message field only reports, for the caller to ask the person something first. With `send` it is the tap that
 * sends the text and each start of a dictation, by a tap or a held finger. With `all` it is every tap on the agent
 * button but the one that stops a dictation, and the button looks switched off.
 */
export type AgentLock = 'none' | 'send' | 'all'

/** Whether the lock keeps a tap on the agent button from its action. */
export function isTapLocked(lock: AgentLock, tap: AgentTap): boolean {
  if (lock === 'all') return tap !== 'stop'
  return lock === 'send' && (tap === 'send' || tap === 'start')
}

/** Whether the lock keeps a held finger and the microphone beside the agent button from starting a dictation. */
export function isDictationLocked(lock: AgentLock): boolean {
  return lock === 'send'
}

/** The icon of the agent button in a state. */
export function getAgentIcon(state: AgentState): AgentIcon {
  if (state.isRecording) return 'stop'
  if (!state.isOpen) return 'chat'
  return state.hasText ? 'send' : 'microphone'
}

/** The fill of the agent button in a state. */
export function getAgentTone(state: AgentState): AgentTone {
  if (state.isRecording) return 'alarm'
  return state.isOpen ? 'accent' : 'glass'
}

/** What a tap does in a state. */
export function getAgentTap(state: AgentState): AgentTap {
  if (state.isRecording) return 'stop'
  if (!state.isOpen) return 'open'
  return state.hasText ? 'send' : 'start'
}

const AGENT_LABELS = {
  open: 'openLabel',
  start: 'talkLabel',
  stop: 'stopLabel',
  send: 'sendLabel',
} as const

/** Which of the words of a message field names the agent button in a state. */
export function getAgentLabel(state: AgentState): (typeof AGENT_LABELS)[AgentTap] {
  return AGENT_LABELS[getAgentTap(state)]
}

/** Whether a text has anything in it but blanks. */
export function hasWords(text: string): boolean {
  return text.trim() !== ''
}
