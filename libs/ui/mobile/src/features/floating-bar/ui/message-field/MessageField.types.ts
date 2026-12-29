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
  readonly closeLabel: string
}

/** What the card of a message field makes room for. */
export interface FieldLayout {
  readonly isWide: boolean
  readonly isOverRow: boolean
  readonly hasTwoButtons: boolean
  readonly isLed: boolean
  readonly isCleared: boolean
}

/**
 * What the text of a message field is given. A wide text takes the whole width of the field, and one over a row runs
 * on under the row of buttons.
 */
export interface MessageTextProps {
  readonly label: string
  readonly placeholder: string
  readonly isOpen: boolean
  readonly isWide: boolean
  readonly isOverRow: boolean
  readonly isReadonly: boolean
  readonly isFinishing: boolean
  readonly recognition?: DictationStatus['recognition'] | undefined
}
