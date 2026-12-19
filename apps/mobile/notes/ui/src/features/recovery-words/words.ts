/** The words of the backup of the recovery words the phone keeps until it is made. */
export const WORDS = {
  backupTitle: 'Back up your identity',
  backupText:
    'Your identity is kept only on this phone. Check the recovery words to bring it back if this phone is lost.',
  check: 'Check the words',
  show: 'Show recovery words',
  done: 'Done',
  written: 'I wrote the words down',
  checkTitle: 'Check the words',
  checkHint: (positions: readonly number[]): string =>
    `Enter words ${positions
      .slice(0, -1)
      .map((position) => `#${position}`)
      .join(', ')} and #${positions.at(-1) ?? ''} from your record.`,
  checkWord: (position: number): string => `Word ${position}`,
  back: 'Back',
  continue: 'Continue',
  wrongWords: 'Some words are not valid.',
  checked: 'Recovery words checked',
  copied: 'Copied. The clipboard is cleared in a minute.',
  notShown: (reason: string): string => `The recovery words could not be shown: ${reason}`,
  notChecked: (reason: string): string => `The recovery words could not be checked: ${reason}`,
  notHandedOff: (reason: string): string => `The recovery words could not be saved: ${reason}`,
} as const
