/** The identity of the phone: the account it belongs to and the phone among the devices of that account. */
export interface PhoneIdentity {
  readonly accountFingerprint: string
  readonly deviceFingerprint: string
}

/** The recovery words as one text, one numbered word a line, for the share sheet and the clipboard. */
export const formatRecoveryWords = (words: readonly string[]): string =>
  words.map((word, index) => `${index + 1}. ${word}`).join('\n')
