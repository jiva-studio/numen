/**
 * The commands of the window over a tab: detach it, unlink it, move it to another window and link
 * it with another tab. Moving and linking offer one item per window and per tab.
 */
import type { CommandItem } from '@numen/plugin-loader'
import { type Command, type FeatureCommands } from '@/entities/command'
import { COMMAND, type CommandInvocation, type CommandTarget } from '@/shared/model/command'
import {
  getAllTabs,
  getEligibleTabs,
  getWindowName,
  type LinkableTab,
  type TabId,
  type TabLinkGroup,
  type TabWindow,
} from '@/entities/tab'
import { TAB_WORDS } from '../words'

/** The tabs of every window and the links between them, as the commands read and change them. */
interface TabLinks {
  readonly tabs: readonly LinkableTab[]
  readonly windows: readonly TabWindow[]
  linkTabs(sourceTabId: TabId, targetTabId: TabId): void
  unlinkTab(tabId: TabId): void
  getGroupOf(this: void, tabId: TabId): TabLinkGroup | null
}

interface TabEntry {
  readonly id: TabId
  readonly title: string
}

/** The tabs of this window, as the commands read them. */
interface WindowTabList {
  getTabs(): readonly TabEntry[]
  getKind(tab: TabId): string | undefined
  /** Whether a tab of this window can be linked. */
  isLinkable(tab: TabId): boolean
}

/** This window, and how a tab of it leaves for another window. */
interface TabMoves {
  readonly windowId?: string
  /** Whether a tab is asking; an asking tab is not moved or detached. */
  isTabAsking(tab: TabId): boolean
  detachTabInPlace(tab: TabId): void
  moveTab(tab: TabId, windowId: string): void
}

export interface TabCommandsDeps {
  readonly tabLinks: TabLinks
  readonly tabs: WindowTabList
  readonly moves: TabMoves
}

const createRows = (deps: TabCommandsDeps): readonly Command[] => {
  const { tabLinks, tabs, moves } = deps
  const getKind = (tab: TabId): string | undefined =>
    tabs.getKind(tab) ?? tabLinks.tabs.find((one) => one.id === tab)?.kind
  const isLinkable = (tab: TabId): boolean =>
    tabs.getTabs().some((one) => one.id === tab)
      ? tabs.isLinkable(tab)
      : tabLinks.tabs.some((one) => one.id === tab)
  const getWindows = () => tabLinks.windows.filter((one) => one.id !== moves.windowId)
  const isMovable = (target: CommandTarget) => target.tab !== '' && !moves.isTabAsking(target.tab)

  const getLinkItems = (target: CommandTarget): readonly CommandItem[] =>
    getEligibleTabs({
      from: target.tab,
      tabs: getAllTabs(tabs.getTabs(), tabLinks.tabs),
      getKind,
      isLinkable,
      getGroupOf: tabLinks.getGroupOf,
    }).map((tab) => ({ id: tab.id, title: tab.title || tab.kind }))

  return [
    {
      id: COMMAND.detachTab,
      text: TAB_WORDS.detach,
      group: 'window',
      isAvailable: isMovable,
    },
    {
      id: COMMAND.unlinkTab,
      text: TAB_WORDS.unlink,
      group: 'window',
      isAvailable: (target) => target.tab !== '' && tabLinks.getGroupOf(target.tab) !== null,
    },
    {
      id: COMMAND.moveTabToWindow,
      text: TAB_WORDS.moveToWindow,
      group: 'window',
      input: 'items',
      isAvailable: (target) => isMovable(target) && getWindows().length > 0,
      listItems: () => getWindows().map((one) => ({ id: one.id, title: getWindowName(one) })),
    },
    {
      id: COMMAND.linkTab,
      text: TAB_WORDS.link,
      group: 'window',
      input: 'items',
      isAvailable: (target) => target.tab !== '' && isLinkable(target.tab),
      listItems: getLinkItems,
    },
  ]
}

const requireTab =
  (run: (invocation: CommandInvocation) => void) =>
  (invocation: CommandInvocation): void => {
    if (invocation.target.tab !== '') run(invocation)
  }

const withItem = (run: (tab: TabId, itemId: string) => void) =>
  requireTab((invocation) => {
    if (invocation.name !== '') run(invocation.target.tab, invocation.name)
  })

/** The commands over a tab. */
export const createTabCommands = (deps: TabCommandsDeps): FeatureCommands => ({
  commands: createRows(deps),
  handlers: {
    [COMMAND.detachTab]: requireTab((invocation) => deps.moves.detachTabInPlace(invocation.target.tab)),
    [COMMAND.unlinkTab]: requireTab((invocation) => deps.tabLinks.unlinkTab(invocation.target.tab)),
    [COMMAND.moveTabToWindow]: withItem((tab, itemId) => deps.moves.moveTab(tab, itemId)),
    [COMMAND.linkTab]: withItem((tab, itemId) => deps.tabLinks.linkTabs(tab, itemId)),
  },
})
