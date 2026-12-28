/**
 * The commands the palette itself owns: close the tab in front, search the vault, open the settings.
 */
import { type Command } from '@/entities/command'
import { COMMAND, createRowKeys, withWhen } from '@/shared/model/command'
import { getCommandKeyChord } from '@numen/workbench'
import { t } from '@/shared/lib/t'

export const createWindowCommands = (agent: string): readonly Command[] => [
  {
    id: COMMAND.closeTab,
    get text() {
      return t('commands.closeTab')
    },
    ...createRowKeys(COMMAND.closeTab, agent),
    group: 'window',
    ...withWhen('window.isTabOpen'),
  },
  {
    id: COMMAND.searchVault,
    get text() {
      return t('commands.searchVault')
    },
    keys: getCommandKeyChord(agent),
    group: 'window',
    ...withWhen(''),
  },
  {
    id: COMMAND.openSettings,
    get text() {
      return t('commands.openSettings')
    },
    group: 'settings',
    iconName: 'settings',
    ...withWhen(''),
  },
]
