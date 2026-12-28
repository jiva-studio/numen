/** The actions that bring an identity to this device: a restore from the words or a kit, and the link of another device, which is off with its reason while Numen Account is off. */
import { Keyboard, KeyRound, Plus, QrCode, RotateCcw, ScanQrCode } from '@lucide/vue'
import type { CardActionItem } from '@numen/ui'
import { t } from '@/shared/lib/t'

export const getRestoreActions = (
  isDisabled: boolean,
  canLink: boolean,
): readonly CardActionItem[] => [
  {
    id: 'restore',
    label: t('restore.restore'),
    icon: RotateCcw,
    isDisabled,
    choices: [
      {
        id: 'restore-words',
        label: t('identity.recoveryWords'),
        detail: t('identity.typeWords'),
        icon: KeyRound,
      },
      {
        id: 'restore-sheets',
        label: t('identity.recoveryKit'),
        detail: t('identity.scanSheets'),
        icon: ScanQrCode,
      },
      {
        id: 'restore-typed',
        label: t('identity.recoveryKit'),
        detail: t('identity.typeSheets'),
        icon: Keyboard,
      },
    ],
  },
  {
    id: 'join',
    label: t('devices.useExisting'),
    icon: QrCode,
    isDisabled: isDisabled || !canLink,
    ...(canLink ? {} : { disabledReason: t('identity.linkNeedsAccount') }),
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
    label: t('identity.create'),
    icon: Plus,
    isDisabled,
    isPrimary: true,
    isLabelKept: true,
  },
]
