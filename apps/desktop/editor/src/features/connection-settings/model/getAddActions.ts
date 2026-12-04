import { Plus } from '@lucide/vue'
import type { CardActionItem } from '@numen/ui'
import { WORDS as words } from '../words'

/** The Add connection action of a group header, disabled while the setting holds as many rows as it takes. */
export function getAddActions(isFull: boolean): readonly CardActionItem[] {
  return [
    {
      id: 'add',
      label: words.connectionAdd,
      icon: Plus,
      isDisabled: isFull,
      isPrimary: true,
      isLabelKept: true,
    },
  ]
}
