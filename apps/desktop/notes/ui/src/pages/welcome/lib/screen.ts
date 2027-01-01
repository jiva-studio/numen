/**
 * What the window offers while it holds no tab.
 *
 * The screen renders these rows and decides nothing, so a test can query what a
 * window on a vault, or on none, presents to the user.
 */
import { formatBytes } from '@numen/ui'
import { type CloudVaultRow, type VaultRow, type WelcomeAction } from '@numen/workbench'
import { getCloudRowId, type CloudVault, type VaultList } from '@/entities/vault'
import { createRowKeys, getBindingKeys, COMMAND, COMMANDS_ROW } from '@/shared/model/command'
import { t } from '@/shared/lib/t'

/** What the welcome screen is drawn over. */
export interface CurrentVault {
  readonly vault: string
  readonly isReady: boolean
}

/** The row that puts the commands up, which is no command of its own. */
export const COMMANDS = COMMANDS_ROW

/**
 * The entry points, in render order. The settings come last and are always offered.
 * The rest depend on a vault: a window showing none offers none of them.
 * A note is offered once the vault has been read, followed by the commands the plugins declare.
 * Every keystroke shown is the one the table binds, so a displayed key is a key that works.
 */
export const createWelcomeActions = (
  currentVault: CurrentVault,
  agent: string,
  contributed: readonly WelcomeAction[] = [],
  getKeyFor?: (id: string) => string | undefined,
): readonly WelcomeAction[] => {
  const getKeys = (id: string) =>
    getKeyFor ? getBindingKeys(getKeyFor(id), agent) : createRowKeys(id, agent)
  const settings: WelcomeAction = {
    id: COMMAND.openSettings,
    text: t('common.settings'),
    ...getKeys(COMMAND.openSettings),
  }
  if (currentVault.vault === '') return [settings]
  const note: readonly WelcomeAction[] = currentVault.isReady
    ? [
        {
          id: COMMAND.createNote,
          text: t('commands.createNote'),
          ...getKeys(COMMAND.createNote),
        },
      ]
    : []
  return [
    { id: COMMAND.searchVault, text: t('palette.search'), ...getKeys(COMMAND.searchVault) },
    { id: COMMANDS, text: t('commands.showCommands'), ...getKeys(COMMAND.openCommands) },
    ...note,
    ...contributed,
    settings,
  ]
}

/**
 * The vaults the installation holds. The current vault is marked, as is one
 * whose folder is missing and one that is read only; the rest carry no mark.
 */
export const createVaultRows = (list: VaultList): readonly VaultRow[] =>
  list.vaults.map((one) => {
    const marks: string[] = []
    if (one.isMissing) {
      marks.push(t('palette.missing'))
    } else if (one.id === list.showing) {
      marks.push(t('palette.current'))
    }
    if (one.isReadOnly) marks.push(t('palette.readOnly'))
    return {
      id: one.id,
      name: one.name,
      path: one.path,
      ...(marks.length > 0 ? { detail: marks.join(', ') } : {}),
    }
  })

/** The vaults of the cloud that are not on this device, each under its name with its size. */
export const createCloudRows = (cloud: readonly CloudVault[]): readonly CloudVaultRow[] =>
  cloud.map((one) => ({
    id: getCloudRowId(one.remoteId),
    name: one.name,
    detail: formatBytes(one.sizeBytes),
  }))
