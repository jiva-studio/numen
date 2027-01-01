/**
 * The state and handlers of the welcome screen: the vault rows, the ways into the vault shown,
 * the shortcut keys on the window, and the command invocations that open a vault or run a way.
 */
import { computed, onMounted, onUnmounted } from 'vue'
import { getVaultForKey, type Tab, type WelcomeAction } from '@numen/workbench'
import { runInBackground, win } from '@numen/ui'
import {
  createInvocation,
  runInvocation,
  type Commands,
  type SearchState,
} from '@/features/command-palette'
import {
  COMMAND,
  createRowKeys,
  getBindingKeys,
  findIcon,
  type CommandDeps,
  type CommandTarget,
  type VaultRef,
} from '@/shared/model/command'
import { getCloudRowId, type CloudVault, type VaultList } from '@/entities/vault'
import { formatError } from '@/shared/api/errors'
import { t } from '@/shared/lib/t'
import { COMMANDS, createCloudRows, createVaultRows, createWelcomeActions } from '../lib/screen'

export interface WelcomeScreenProps {
  vaultList: VaultList
  cloudVaults?: readonly CloudVault[] | undefined
  tabs: readonly Tab[]
  commands: Commands
  search: SearchState
  doing: CommandDeps
  getTarget: () => CommandTarget
  pluginWays: readonly WelcomeAction[]
  runCommand: (id: string, target: CommandTarget) => void
  agent: string
  getKeyFor?: ((id: string) => string | undefined) | undefined
  openCurrentVault?: (() => void) | undefined
}

function getFooter(props: WelcomeScreenProps) {
  const icon = findIcon(COMMAND.createVault)
  const keys = props.getKeyFor
    ? getBindingKeys(props.getKeyFor(COMMAND.createVault), props.agent)
    : createRowKeys(COMMAND.createVault, props.agent)
  return {
    text: t('commands.createVault'),
    detail: t('welcome.chooseFolder'),
    ...(icon ? { icon } : {}),
    ...keys,
  }
}

export function useWelcomeScreen(props: WelcomeScreenProps) {
  const adding = computed(() => getFooter(props))

  const ways = computed(() => {
    const target = props.getTarget()
    return createWelcomeActions(
      { vault: target.vault.id, isReady: target.isReady },
      props.agent,
      props.pluginWays,
      props.getKeyFor,
    ).map((one) => {
      const icon = one.icon ?? findIcon(one.id)
      return { ...one, ...(icon ? { icon } : {}) }
    })
  })

  const vaults = computed(() => createVaultRows(props.vaultList))

  const cloud = computed(() => createCloudRows(props.cloudVaults ?? []))

  /** Whether the welcome screen is the one the user is viewing and typing into. */
  const isWelcoming = computed(
    () => props.tabs.length === 0 && !props.search.open.value && !props.commands.palette.open.value,
  )

  function onRun(id: string): void {
    if (id !== COMMANDS) {
      props.runCommand(id, props.getTarget())
      return
    }
    props.search.setOpen(false)
    props.commands.palette.setOpen(true)
  }

  function onOpen(id: string): void {
    const vault = findVault(id)
    if (!vault) return
    if (id === props.vaultList.showing) {
      props.openCurrentVault?.()
      return
    }
    runInBackground(
      runInvocation(
        createInvocation(COMMAND.openVault, { ...props.getTarget(), vault }),
        props.doing,
      ),
      (error) => props.doing.writeMessage(formatError(error), 'error'),
    )
  }

  function onTakeFooter(): void {
    props.runCommand(COMMAND.createVault, props.getTarget())
  }

  function onKeyDown(event: KeyboardEvent): void {
    if (event.defaultPrevented || !isWelcoming.value) return
    const rows = [...vaults.value, ...cloud.value]
    const pos = getVaultForKey(event, rows.length)
    const one = pos === null ? undefined : rows[pos]
    if (!one) return
    event.preventDefault()
    onOpen(one.id)
  }

  function findVault(id: string): VaultRef | undefined {
    const local = props.vaultList.vaults.find((one) => one.id === id)
    if (local) return { id: local.id, name: local.name }
    const remote = props.cloudVaults?.find((one) => getCloudRowId(one.remoteId) === id)
    return remote ? { id, name: remote.name } : undefined
  }

  onMounted(() => win.addEventListener('keydown', onKeyDown))
  onUnmounted(() => win.removeEventListener('keydown', onKeyDown))

  return {
    adding,
    ways,
    vaults,
    cloud,
    onRun,
    onOpen,
    onTakeFooter,
  }
}
