/**
 * The entries the application places in slots with commands of its own, kept apart from the entries of
 * the plugins and merged with them before the slots read them.
 */
import type { DeclaredSlotEntry } from '@numen/plugin-host'
import { t } from '@/shared/lib/t'

/** The owner of the entries of the application, as the owner of its commands. */
const APP_PLACEMENT_OWNER = 'app'

export const APP_SLOT_ENTRIES: readonly DeclaredSlotEntry[] = [
  {
    pluginId: APP_PLACEMENT_OWNER,
    slot: 'titleBar.commands',
    command: 'app:settings.open',
    get title() {
      return t('commands.openSettings')
    },
    group: 'settings',
    when: 'window.isVaultOpen',
  },
  {
    pluginId: APP_PLACEMENT_OWNER,
    slot: 'tabStrip.context',
    command: 'app:tab.moveToWindow',
    group: '0-window',
    order: 10,
  },
  {
    pluginId: APP_PLACEMENT_OWNER,
    slot: 'tabStrip.context',
    command: 'app:tab.detach',
    group: '0-window',
    order: 20,
  },
  {
    pluginId: APP_PLACEMENT_OWNER,
    slot: 'tabStrip.context',
    command: 'app:tab.link',
    group: '1-link',
    order: 10,
  },
  {
    pluginId: APP_PLACEMENT_OWNER,
    slot: 'tabStrip.context',
    command: 'app:tab.unlink',
    group: '1-link',
    order: 20,
  },
]
