/** The actions that bring an identity to this device: a restore from the words or a kit, and the link of another device, which is off with its reason while Numen Account is off. */
import { Keyboard, KeyRound, Plus, QrCode, RotateCcw, ScanQrCode } from '@lucide/vue'
import type { Result } from '@numen/result'
import type { CardActionItem } from '@numen/ui'
import { WORDS as words } from '../../words'

export const getRestoreActions = (
  isDisabled: boolean,
  canLink: boolean,
): readonly CardActionItem[] => [
  {
    id: 'restore',
    label: words.identityRestore,
    icon: RotateCcw,
    isDisabled,
    choices: [
      {
        id: 'restore-words',
        label: words.identityRestoreFromWords,
        detail: words.identityRestoreFromWordsDetail,
        icon: KeyRound,
      },
      {
        id: 'restore-sheets',
        label: words.identityRestoreKit,
        detail: words.identityRestoreScanDetail,
        icon: ScanQrCode,
      },
      {
        id: 'restore-typed',
        label: words.identityRestoreKit,
        detail: words.identityRestoreTypeDetail,
        icon: Keyboard,
      },
    ],
  },
  {
    id: 'join',
    label: words.identityJoin,
    icon: QrCode,
    isDisabled: isDisabled || !canLink,
    ...(canLink ? {} : { disabledReason: words.identityLinkNeedsAccount }),
  },
]

/** The actions of a device with no identity: the restores, the link of another device and the creation. */
export const getNoneActions = (
  isDisabled: boolean,
  canLink: boolean,
): readonly CardActionItem[] => [
  ...getRestoreActions(isDisabled, canLink),
  {
    id: 'create',
    label: words.identityCreate,
    icon: Plus,
    isDisabled,
    isPrimary: true,
    isLabelKept: true,
  },
]

/** Deletes the identity of this device before the link of another device takes its place. */
export const deleteBeforeJoin = async (
  remove: () => Promise<Result<unknown, string>>,
  join: () => void,
  report: (problem: string) => void,
): Promise<void> => {
  const removed = await remove()
  if (removed.ok) join()
  else report(removed.error)
}
