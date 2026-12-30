import { computed, type Component } from 'vue'
import type { MenuItem } from '@numen/ui'
import { useSlotMenu, type CommandTarget } from '@numen/plugin-sdk'
import { CREATE_NOTE } from '../lib/commands'
import type { createNodeIdMap } from '../lib/nodeIdMap'
import { t } from '../lib/t'
import type { NoteType } from '../lib/noteGraph'
import type { PlexTabDeps } from './plexDeps'
import type { MenuRequest } from '../lib/plexRequests'
import { createFailureReporter } from './createFailureReporter'

/** The words of the rows the menu on a node writes itself. */
const MENU_WORDS = {
  get loadingText() {
    return t('menu.loading')
  },
}

/** What the menu on a node is over: where it was requested, and the note of the node. */
interface NodeMenuTarget {
  readonly request: MenuRequest
  readonly target: CommandTarget
}

export function usePlexMenu(options: {
  map: ReturnType<typeof createNodeIdMap>
  tabDeps: PlexTabDeps
  getName: (path: string) => string
  getType: (node: string) => NoteType
  getTabKind: (node: string) => string | undefined
  showCreated: (path: string) => Promise<void>
  dismissOthers: (reason: 'graph' | 'explicit') => void
}) {
  const { map, tabDeps: deps, getName, getType, getTabKind, showCreated, dismissOthers } = options
  const reportFailure = createFailureReporter(deps)
  const nodeMenu = useSlotMenu<NodeMenuTarget>({
    listItems: (command, { target }) => deps.menu.listItems(command, target),
    words: MENU_WORDS,
    onError: reportFailure,
  })
  const request = computed(() => nodeMenu.target.value?.request ?? null)
  const menuItems = computed<readonly MenuItem[]>(() => nodeMenu.menu.value?.items ?? [])

  const getNodeTarget = (node: string, path: string): CommandTarget => ({
    path,
    title: getName(path),
    isFolder: false,
    others: [],
    tab: '',
    noteType: getType(node),
  })

  /** The vault root over this tab: the target of a place where there is no node. */
  const getCanvasTarget = (): CommandTarget => ({
    path: '',
    title: '',
    isFolder: true,
    others: [],
    tab: deps.tabId,
  })

  const close = () => nodeMenu.close()

  const dismiss = (reason: 'graph' | 'explicit' = 'explicit') => {
    close()
    dismissOthers(reason)
  }

  const openMenu = (menuRequest: MenuRequest) => {
    close()
    const path = menuRequest.node === null ? '' : map.getNodePath(menuRequest.node)
    if (menuRequest.node !== null && !path) return
    const target =
      menuRequest.node === null ? getCanvasTarget() : getNodeTarget(menuRequest.node, path ?? '')
    nodeMenu.open(() => ({
      target: { request: menuRequest, target },
      entries: deps.menu.getMenuEntries(target),
    }))
  }

  const chooseMenuItem = (id: string) => {
    const choice = nodeMenu.pick(id)
    if (!choice) return
    deps.menu
      .runCommand(choice.command, choice.target.target, choice.itemId, choice.values)
      .then((made) => (choice.command === CREATE_NOTE && made ? showCreated(made) : undefined))
      .catch(reportFailure)
  }

  /** The icon of a row, which is the one of the command or submenu of its entry. */
  const getMenuIcon = (id: string): Component | null =>
    (nodeMenu.getIcon(id) as Component | undefined) ?? null

  /** The icon a node is shownPaths with, and nothing for an ordinary note. */
  const getNodeIcon = (node: string): Component | null => {
    const tabKind = getTabKind(node)
    return tabKind === undefined ? null : deps.window.getNoteIcon(tabKind)
  }

  const makeNote = async (): Promise<void> => {
    const made = await deps.menu.runCommand(CREATE_NOTE, getCanvasTarget())
    if (made) await showCreated(made)
  }

  return {
    request,
    menuItems,
    getMenuIcon,
    getNodeIcon,
    openMenu,
    dismiss,
    chooseMenuItem,
    makeNote,
  }
}
