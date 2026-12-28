/**
 * The shared commands of the application, as the window lists and runs them: the handlers the
 * plugins declare under `contributes.handlers`, each run by its plugin's frontend where it registered
 * the handler and by its backend otherwise.
 */
import {
  isSharedCommand,
  type CommandItem,
  type CommandNote,
  type JsonObject,
  type JsonValue,
} from '@numen/plugin-sdk'
import { formatCommandId } from '../commandId'
import type { WhenSettings } from '../when'
import { isCommandAvailable } from './commandWhen'
import { reportError, runCommand } from './events'
import type { HostRegistry } from './registry'
import type { CommandRun, HandlerDeclaration, HostDeps } from './types'

/** Joins the plugin id and the id of an item a handler offers, in the id of a shared command's item. */
const ITEM_SEPARATOR = ':'

/** Whether the full id is a shared command of the application. */

/** The items one handler offers of its own, and undefined for a handler that offers none. */
type HandlerItems = readonly CommandItem[] | undefined

/** What the handlers of the shared commands are read from and run through. */
interface HandlerParts {
  readonly deps: Pick<HostDeps, 'commands' | 'plugins' | 'window'>
  readonly registry: HostRegistry
}

function listMatchingHandlers(
  { deps, registry }: HandlerParts,
  command: string,
  note: CommandNote,
) {
  const matching = (deps.commands.getHandlerDeclarations() ?? [])
    .filter((one) => one.command === command && !registry.plugins.disposed.has(one.pluginId))
    .filter((one) =>
      one.hasItems ? note.path !== '' : isCommandAvailable(one, note, deps.commands),
    )
    .sort((a, b) => a.pluginId.localeCompare(b.pluginId))
  return removeReplacedHandlers(matching, deps.commands.getWindowValues()?.config)
}

function removeReplacedHandlers(
  matching: readonly HandlerDeclaration[],
  config: WhenSettings | undefined,
): readonly HandlerDeclaration[] {
  const isReplaced = (one: HandlerDeclaration, contract: string): boolean => {
    const provider = getChosenProvider(config, contract)
    return (
      provider !== one.pluginId &&
      matching.some(
        (other) =>
          other.pluginId === provider && !other.hasItems && other.contracts?.includes(contract),
      )
    )
  }
  return matching.filter((one) => !one.contracts?.some((contract) => isReplaced(one, contract)))
}

const getMember = (value: JsonValue | undefined, name: string): JsonValue | undefined =>
  typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as JsonObject)[name]
    : undefined

const getChosenProvider = (config: WhenSettings | undefined, contract: string) =>
  getMember(getMember(getMember(config, 'app'), contract), 'provider')

const findEntry = ({ registry }: HandlerParts, handler: HandlerDeclaration) =>
  registry.handlers.value.get(formatCommandId(handler.pluginId, handler.command))

async function findStartedEntry(parts: HandlerParts, handler: HandlerDeclaration) {
  const entry = findEntry(parts, handler)
  const { plugins } = parts.deps
  if (entry || plugins.hasPluginFrontend(handler.pluginId) === false) return entry
  await plugins.startPlugin(handler.pluginId)
  return findEntry(parts, handler)
}

async function listOwnItems(
  parts: HandlerParts,
  handler: HandlerDeclaration,
  note: CommandNote,
): Promise<HandlerItems> {
  try {
    const entry = await findStartedEntry(parts, handler)
    if (entry?.reg.listItems) return await entry.reg.listItems(note)
    if (!entry && (handler.hasItems || handler.canListFileItems)) {
      return await parts.deps.commands.listBackendHandlerItems(
        handler.pluginId,
        handler.command,
        note,
      )
    }
  } catch (error) {
    reportError(parts.deps, handler.pluginId, error)
    return []
  }
  return undefined
}

/** One run of a shared command over the note. */
export interface SharedRun extends CommandRun {
  readonly note: CommandNote
}

async function runHandler(
  parts: HandlerParts,
  handler: HandlerDeclaration,
  run: SharedRun,
): Promise<void> {
  const { deps } = parts
  const entry = await findStartedEntry(parts, handler)
  if (entry) {
    await runCommand(deps, entry, run)
    return
  }
  try {
    await deps.commands.runBackendHandler({
      pluginId: handler.pluginId,
      command: handler.command,
      target: run.note,
      itemId: run.itemId,
      values: run.values,
    })
  } catch (error) {
    if (run.isAwaited) throw error
    reportError(deps, handler.pluginId, error)
  }
}

async function listHandlerItems(
  parts: HandlerParts,
  command: string,
  note: CommandNote,
): Promise<readonly CommandItem[]> {
  const handlers = listMatchingHandlers(parts, command, note)
  const own = await Promise.all(handlers.map((one) => listOwnItems(parts, one, note)))
  const getTitle = (one: HandlerDeclaration): string =>
    handlers.length > 1 ? (one.pluginName ?? one.title) : one.title
  if (own.every((one) => one === undefined)) {
    return handlers.map((one) => ({ id: one.pluginId, title: getTitle(one) }))
  }
  const choices = handlers.flatMap((handler, index) =>
    (own[index] ?? [{ id: '', title: getTitle(handler) }]).map((item) => ({
      handler,
      item: {
        id: item.id === '' ? handler.pluginId : handler.pluginId + ITEM_SEPARATOR + item.id,
        title: item.title,
        ...(item.detail === undefined ? {} : { detail: item.detail }),
        group: item.group ?? handler.pluginId,
      },
    })),
  )
  const [first] = choices
  if (choices.length === 1 && first && canOfferFileItems(first.handler)) {
    return [{ id: first.item.id, title: first.handler.title }]
  }
  const title = first?.handler.title
  const hasSharedTitle =
    choices.some(({ handler }) => canOfferFileItems(handler)) &&
    choices.every(({ handler }) => handler.title === title)
  return choices.map(({ item }) =>
    hasSharedTitle && title ? { ...item, commandTitle: title } : item,
  )
}

const canOfferFileItems = (handler: HandlerDeclaration): boolean =>
  handler.canListFileItems === true && !handler.hasItems

async function runSharedCommand(
  parts: HandlerParts,
  command: string,
  run: SharedRun,
): Promise<boolean> {
  const { note, values } = run
  const handlers = listMatchingHandlers(parts, command, note)
  let itemId = run.itemId
  if (itemId === undefined && handlers.some(canOfferFileItems)) {
    const items = await listHandlerItems(parts, command, note)
    const [only] = items
    if (items.length !== 1 || !only) return false
    itemId = only.id
  }
  if (itemId === undefined) {
    const [only] = handlers
    if (handlers.length !== 1 || !only) return false
    await runHandler(parts, only, { note, values, isAwaited: run.isAwaited })
    return true
  }
  const pick = findHandlerPick(handlers, itemId)
  if (!pick) return false
  await runHandler(parts, pick.handler, {
    note,
    itemId: pick.itemId,
    values,
    isAwaited: run.isAwaited,
  })
  return true
}

function findHandlerPick(handlers: readonly HandlerDeclaration[], itemId: string) {
  const separator = itemId.indexOf(ITEM_SEPARATOR)
  const pluginId = separator < 0 ? itemId : itemId.slice(0, separator)
  const handler = handlers.find((one) => one.pluginId === pluginId)
  if (!handler) return undefined
  return { handler, itemId: separator < 0 ? undefined : itemId.slice(separator + 1) }
}

export function createHandlerApi(
  deps: Pick<HostDeps, 'commands' | 'plugins' | 'window'>,
  registry: HostRegistry,
) {
  const parts: HandlerParts = { deps, registry }
  return {
    isSharedCommand,
    listHandlerItems: (command: string, note: CommandNote) =>
      listHandlerItems(parts, command, note),
    runSharedCommand: (command: string, run: SharedRun) => runSharedCommand(parts, command, run),
  }
}
