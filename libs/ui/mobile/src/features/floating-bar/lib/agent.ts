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
 * Which taps on the agent button only report that they were made, for the caller to ask the person something first:
 * none, the one that sends the text, or all but the one that stops a dictation. With all, the button looks switched off.
 */
export type AgentLock = 'none' | 'send' | 'all'

/** Whether the lock keeps a tap from its action. */
export function isTapLocked(lock: AgentLock, tap: AgentTap): boolean {
  return lock === 'all' ? tap !== 'stop' : lock === tap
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
