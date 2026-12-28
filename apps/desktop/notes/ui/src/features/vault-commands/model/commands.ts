/**
 * The commands over the vaults an installation holds: go to a note by name, switch to another vault,
 * add, rename and remove one, and empty the trash of the vault.
 *
 * A vault is not a note. It holds the user's folder, and each of these commands moves the window to
 * a different location than it was at.
 */
import { type Command, type FeatureCommands } from '@/entities/command'
import {
  COMMAND,
  ROW,
  createRowKeys,
  withWhen,
  type CommandInvocation,
  type VaultRef,
} from '@/shared/model/command'
import {
  findCloudRemoteId,
  type CloudVaults,
  type RemoteVaults,
  type Vaults,
} from '@/entities/vault'
import type { PickerHost } from '@numen/plugin-host'
import type { MessageWriter } from '@/shared/model/notices/messages'
import { t } from '@/shared/lib/t'
import { openCloudVault } from './openCloudVault'
import { openAfterSavingTabs, type TabsHold } from './leaveVault'

/** What getting a cloud vault uses: the vaults known, the calls that get one, and the question of where. */
interface CloudVaultsDeps {
  readonly known: Pick<CloudVaults, 'all' | 'refresh'>
  readonly remote: Pick<RemoteVaults, 'suggestPath' | 'open'>
  readonly ask: Pick<PickerHost, 'selectOption'>
}

/**
 * What the commands over the vaults use of the window. `tabsHold` holds the writes of the open tabs
 * while the window changes vault, so a write cannot reach the vault it switches to. `reload` draws
 * the page again on the vault the window shows now, because what the page holds belongs to the
 * vault that has gone. `setVaultName` updates the displayed name of one vault in the list.
 * `cloud` is what getting a cloud vault onto this device uses. `clearTrash` returns how many files it
 * could not delete.
 */
export interface VaultCommandsDeps {
  readonly vaults: Vaults
  readonly cloud: CloudVaultsDeps
  readonly clearTrash: () => Promise<number>
  readonly tabsHold?: TabsHold | undefined
  readonly setVaultName: (vault: VaultRef) => void
  readonly reload: () => void
  readonly writeMessage: MessageWriter
}

const showVault = async (id: string, deps: VaultCommandsDeps): Promise<void> => {
  if (!id) return
  const open = deps.tabsHold
    ? openAfterSavingTabs(deps.vaults.open, deps.tabsHold)
    : deps.vaults.open
  const answer = await open(id)
  if (!answer.ok) return deps.writeMessage(t(`vaultErrors.${answer.error}`), 'error')
  deps.reload()
}

const openVault = async (id: string, deps: VaultCommandsDeps): Promise<void> => {
  const remoteId = findCloudRemoteId(id)
  if (!remoteId) return showVault(id, deps)
  const vault = deps.cloud.known.all.value.find((one) => one.remoteId === remoteId)
  if (!vault) return
  await openCloudVault(vault, {
    vaults: deps.vaults,
    remote: deps.cloud.remote,
    ask: deps.cloud.ask,
    writeMessage: deps.writeMessage,
    showVault: (shown) => showVault(shown, deps),
  })
  await deps.cloud.known.refresh()
}

const addVault = async (deps: VaultCommandsDeps): Promise<void> => {
  const path = await deps.vaults.choose(t('vault.chooseFolder'))
  if (!path) return
  const answer = await deps.vaults.add(path, '')
  if (!answer.ok) return deps.writeMessage(t(`vaultErrors.${answer.error}`), 'error')
  if (!answer.value) return
  await showVault(answer.value.id, deps)
}

const renameVault = async (
  invocation: CommandInvocation,
  deps: VaultCommandsDeps,
): Promise<void> => {
  if (!invocation.name || invocation.name === invocation.target.vault.name) return
  const answer = await deps.vaults.rename(invocation.target.vault.id, invocation.name)
  if (!answer.ok) return deps.writeMessage(t(`vaultErrors.${answer.error}`), 'error')
  if (answer.value) deps.setVaultName({ id: answer.value.id, name: answer.value.name })
}

const removeVault = async (
  invocation: CommandInvocation,
  deps: VaultCommandsDeps,
  shouldErase: boolean,
): Promise<void> => {
  const answer = await deps.vaults.remove(invocation.target.vault.id, shouldErase)
  if (!answer.ok) deps.writeMessage(t(`vaultErrors.${answer.error}`), 'error')
}

const clearVaultTrash = async (deps: VaultCommandsDeps): Promise<void> => {
  const undeleted = await deps.clearTrash()
  if (undeleted > 0) deps.writeMessage(t('vault.undeleted', { count: undeleted }), 'error')
}

const createOpenRows = (agent: string): readonly Command[] => [
  {
    id: ROW.goToNote,
    command: COMMAND.openFile,
    get text() {
      return t('commands.goToNote')
    },
    ...createRowKeys(ROW.goToNote, agent),
    group: 'vault',
    input: 'note',
    ...withWhen('window.isVaultReady'),
  },
  {
    id: COMMAND.openVault,
    get text() {
      return t('commands.openVault')
    },
    group: 'vault',
    input: 'vault',
    ...withWhen(''),
  },
  {
    id: COMMAND.createVault,
    get text() {
      return t('commands.createVault')
    },
    ...createRowKeys(COMMAND.createVault, agent),
    group: 'vault',
    ...withWhen(''),
  },
  {
    id: COMMAND.renameVault,
    get text() {
      return t('commands.renameVault')
    },
    group: 'vault',
    input: 'name',
    ...withWhen('window.isVaultOpen'),
    getFieldText: (target) => target.vault.name,
  },
]

const createRemovalRows = (): readonly Command[] => [
  {
    id: COMMAND.removeVault,
    get text() {
      return t('commands.removeVault')
    },
    group: 'vault',
    input: 'vault',
    next: 'confirmation',
    ...withWhen(''),
    answers: {
      get keeps() {
        return t('vault.keepVault')
      },
      get retainedNotice() {
        return t('vault.noChanges')
      },
      get action() {
        return t('vault.remove')
      },
      get detail() {
        return t('vault.folderStays')
      },
    },
  },
  {
    id: COMMAND.eraseVault,
    get text() {
      return t('commands.eraseVault')
    },
    group: 'vault',
    input: 'vault',
    next: 'retypedName',
    ...withWhen(''),
    warns: {
      get action() {
        return t('vault.erase')
      },
      get detail() {
        return t('vault.folderToTrash')
      },
      get back() {
        return t('vault.typeName')
      },
    },
  },
  {
    id: COMMAND.emptyTrash,
    get text() {
      return t('commands.emptyTrash')
    },
    group: 'vault',
    input: 'confirmation',
    ...withWhen('window.isVaultReady'),
    answers: {
      get keeps() {
        return t('vault.keepTrash')
      },
      get retainedNotice() {
        return t('vault.noChanges')
      },
      get action() {
        return t('vault.emptyTrashOf')
      },
      get detail() {
        return t('vault.cannotUndo')
      },
    },
  },
]

/** The commands over the vaults. Going to a note runs the command that opens a file. */
export const createVaultCommands = (deps: VaultCommandsDeps, agent: string): FeatureCommands => ({
  commands: [...createOpenRows(agent), ...createRemovalRows()],
  handlers: {
    [COMMAND.openVault]: (invocation) => openVault(invocation.target.vault.id, deps),
    [COMMAND.createVault]: () => addVault(deps),
    [COMMAND.renameVault]: (invocation) => renameVault(invocation, deps),
    [COMMAND.removeVault]: (invocation) => removeVault(invocation, deps, false),
    [COMMAND.eraseVault]: (invocation) => removeVault(invocation, deps, true),
    [COMMAND.emptyTrash]: () => clearVaultTrash(deps),
  },
})
