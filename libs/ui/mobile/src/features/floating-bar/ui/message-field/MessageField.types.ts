/** Dictation feedback shown beside the message draft. */
export interface DictationStatus {
  readonly error: string | null
  readonly isFinishing: boolean
}

/** The words of a message field, each with an English default. */
export interface MessageFieldWords {
  readonly fieldLabel: string
  readonly placeholder: string
  readonly listening: string
  readonly finishingDictation: string
  readonly openLabel: string
  readonly sendLabel: string
  readonly talkLabel: string
  readonly closeLabel: string
  readonly cancelLabel: string
}

export const MESSAGE_FIELD_WORDS: MessageFieldWords = {
  fieldLabel: 'Message',
  placeholder: 'Message',
  listening: 'Listening…',
  finishingDictation: 'Finishing dictation…',
  openLabel: 'Write a message; hold to talk',
  sendLabel: 'Send; hold to talk',
  talkLabel: 'Hold to talk',
  closeLabel: 'Close',
  cancelLabel: 'Cancel recording',
}
