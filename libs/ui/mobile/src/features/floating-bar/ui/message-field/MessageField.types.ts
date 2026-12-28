/** Dictation feedback shown beside the message draft. `getLevel` reads the loudness of the voice, from 0 to 1. */
export interface DictationStatus {
  readonly error: string | null
  readonly recognition?: { readonly draft: string; readonly start: number }
  readonly isRecording?: boolean
  readonly isFinishing: boolean
  readonly getLevel?: () => number
}

/** The words of a message field. The labels of open, send, talk and stop name the agent button in its states. */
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
