import { Plus } from '@lucide/vue'
import type { CardActionItem } from '@numen/ui'
import { t } from '@/shared/lib/t'

/** The Add connection action of a group header, disabled while the setting holds as many rows as it takes. */
export function getAddActions(isFull: boolean): readonly CardActionItem[] {
  return [
    {
      id: 'add',
      label: t('connections.add'),
      icon: Plus,
      isDisabled: isFull,
      isPrimary: true,
      isLabelKept: true,
    },
  ]
}
