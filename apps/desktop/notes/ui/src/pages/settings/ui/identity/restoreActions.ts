/** The actions that bring an identity to this device: a restore from the words or a kit, and the link of another device. */
import { Keyboard, KeyRound, QrCode, RotateCcw, ScanQrCode } from '@lucide/vue'
import type { CardActionItem } from '@numen/ui'
import { WORDS as words } from '../../words'

export const getRestoreActions = (isDisabled: boolean): readonly CardActionItem[] => [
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
  { id: 'join', label: words.identityJoin, icon: QrCode, isDisabled },
]
