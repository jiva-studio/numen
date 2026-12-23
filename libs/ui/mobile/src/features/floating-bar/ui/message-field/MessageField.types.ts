/** Dictation feedback shown beside the message draft. `getLevel` reads the loudness of the voice, from 0 to 1. */
export interface DictationStatus {
  readonly error: string | null
  readonly recognition?: { readonly draft: string; readonly start: number }
  readonly isRecording?: boolean
  readonly isFinishing: boolean
  readonly getLevel?: () => number
}

/** The words of a message field, each with an English default. */
export interface MessageFieldWords {
  readonly fieldLabel: string
  readonly placeholder: string
  readonly listening: string
  readonly openLabel: string
  readonly sendLabel: string
  readonly talkLabel: string
  readonly stopLabel: string
  readonly clearLabel: string
}

export const MESSAGE_FIELD_WORDS: MessageFieldWords = {
  fieldLabel: 'Message',
  placeholder: 'Message',
  listening: 'Listening…',
  openLabel: 'Write a message',
  sendLabel: 'Send',
  talkLabel: 'Start dictation',
  stopLabel: 'Stop dictation',
  clearLabel: 'Clear',
}
