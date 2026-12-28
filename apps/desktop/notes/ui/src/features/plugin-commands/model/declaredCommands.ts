/**
 * The commands the enabled plugins declare, offered in the palette: one step
 * for each required argument (an optional one is for a caller that is not a person),
 * and the run handed to the plugin's backend.
 */
import type { CommandRegistry } from '@/shared/model/command'
import { computed, shallowRef, watch, type ShallowRef } from 'vue'
import {
  createWhenReader,
  type CommandDeclaration,
  type CommandItem,
  type DeclaredSlotPoint,
  type HandlerDeclaration,
  type JsonObject,
  type WhenReader,
  type WhenSettings,
} from '@numen/plugin-host'
import type { Command } from '@/entities/command'
import type { CommandInvocation, CommandTarget } from '@/shared/model/command'
import { createNamedIcon } from '@numen/ui'
import type { Writable } from '@/entities/tab'
import {
  getPaletteId,
  type DeclaredCommand,
  type DeclaredCommandsApi,
  type DeclaredKeybinding,
  type DeclaredSlot,
} from '@/entities/plugin'
import { createWhenAvailability, getWhenGroup, type WindowWhenContext } from '../lib/whenContext'
import { getConfirmation } from '../lib/confirmation'
import { createPaletteNotes, type PaletteNotesDeps } from './paletteNotes'
import {
  translateCommand,
  translateHandler,
  translateSlot,
  translateSlotPoint,
} from './translatedDeclarations'

/** The items a command of a plugin offers over a file. */
type ListItems = (
  command: Pick<DeclaredCommand, 'pluginId' | 'id'>,
  path: string,
) => Promise<readonly CommandItem[]>

function createDeclaredPaletteCommands(
  declared: readonly DeclaredCommand[],
  context: WindowWhenContext,
  listItems: ListItems,
): readonly Command[] {
  const isWhenAvailable = createWhenAvailability(context)
  return declared.map((one): Command => {
    const required = one.arguments.filter(({ isRequired }) => isRequired)
    return {
      id: getPaletteId(one),
      text: one.title,
      group: getWhenGroup(context.whenReader.getCondition(one.when)),
      ...(one.icon ? { icon: createNamedIcon(one.icon) } : {}),
      ...(one.hasItems
        ? {
            input: 'items' as const,
            listItems: (target: CommandTarget) => listItems(one, target.file || target.path),
          }
        : {}),
      ...getConfirmation(one, {
        hasItems: one.hasItems === true,
        hasArguments: required.length > 0,
      }),
      ...(required.length > 0
        ? {
            input: 'arguments' as const,
            prompts: required.map(({ name, title, isRequired }) => ({
              name,
              title,
              isRequired,
            })),
          }
        : {}),
      ...(one.when ? { when: one.when } : {}),
      // The versions a command with items runs over are the core's to list, over any file.
      isAvailable: (target) =>
        target.isReady &&
        (one.hasItems ? (target.file || target.path) !== '' : isWhenAvailable(one.when, target)),
    }
  })
}

const hold = <T>(held: ShallowRef<readonly T[] | undefined>, received: readonly T[]): void => {
  if (!isSameList(held.value, received)) held.value = received
}

const isSameList = <T>(current: readonly T[] | undefined, received: readonly T[]): boolean =>
  current !== undefined && JSON.stringify(current) === JSON.stringify(received)

/** What the lists of declarations are read through. */
export interface DeclaredStateDeps {
  readonly list: DeclaredCommandsApi['listDeclaredCommands']
  readonly getConfig?: () => WhenSettings
  readonly whenReader?: WhenReader
  readonly getVaultFlags?: (vaultId: string) => JsonObject
  readonly paletteNotes?: PaletteNotesDeps
}

export interface DeclaredCommandsDeps extends DeclaredStateDeps {
  readonly state?: DeclaredState
  readonly registry?: Pick<CommandRegistry, 'register'>
  readonly run: DeclaredCommandsApi['runDeclaredCommand']
  readonly isListed?: (id: string) => boolean
  readonly hasBackend?: (pluginId: string) => boolean
  readonly listItems: ListItems
}

const createCommandDeclaration = (command: DeclaredCommand): CommandDeclaration => {
  const declaration: Writable<CommandDeclaration> = {
    pluginId: command.pluginId,
    id: command.id,
    title: command.title,
  }
  if (command.icon) declaration.icon = command.icon
  if (command.when) declaration.when = command.when
  if (command.answers) declaration.answers = command.answers
  if (command.warns) declaration.warns = command.warns
  return declaration
}

const toDeclaredRun = (one: DeclaredCommand, invocation: CommandInvocation) => ({
  path: invocation.target.file,
  values: invocation.values ?? {},
  ...(invocation.target.isTargetNamed ? { isTargetNamed: true } : {}),
  ...(one.hasItems ? { itemId: invocation.name } : {}),
})

/**
 * The lists the enabled plugins declare, reloaded by `load`: commands, slots, shared handlers and
 * keybindings, and what the conditions of the commands read.
 */
export function createDeclaredState(deps: DeclaredStateDeps) {
  const { list } = deps
  const declared = shallowRef<readonly DeclaredCommand[] | undefined>(undefined)
  const declaredSlots = shallowRef<readonly DeclaredSlot[] | undefined>(undefined)
  const declaredSlotPoints = shallowRef<readonly DeclaredSlotPoint[] | undefined>(undefined)
  const declaredHandlers = shallowRef<readonly HandlerDeclaration[] | undefined>(undefined)
  const declaredKeybindings = shallowRef<readonly DeclaredKeybinding[] | undefined>(undefined)
  const contentTypes = shallowRef<Readonly<Record<string, string>>>({})
  const paletteNotes = deps.paletteNotes ? createPaletteNotes(deps.paletteNotes) : undefined
  const whenContext: WindowWhenContext = {
    getContentTypes: () => contentTypes.value,
    getConfig: deps.getConfig ?? (() => ({})),
    whenReader: deps.whenReader ?? createWhenReader(),
    ...(deps.getVaultFlags ? { getVaultFlags: deps.getVaultFlags } : {}),
    ...(paletteNotes ? { getNote: paletteNotes.getNote, forgetNotes: paletteNotes.reset } : {}),
  }
  const translatedCommands = computed(() => declared.value?.map(translateCommand))
  let newest = 0
  const isFirstListSettled = shallowRef(false)

  const waitForFirstList = (): Promise<void> =>
    isFirstListSettled.value
      ? Promise.resolve()
      : new Promise((resolve) => {
          const stop = watch(
            isFirstListSettled,
            (isSettled) => {
              if (!isSettled) return
              stop()
              resolve()
            },
            { flush: 'sync' },
          )
        })

  const read = async (): Promise<void> => {
    newest += 1
    const mine = newest
    const commands = await list()
    if (mine !== newest) return
    // An answer equal to the lists held keeps them, so the commands are not registered again while
    // the palette lists them.
    const handlers = commands.handlers ?? []
    hold(declared, commands.commands)
    hold(declaredSlots, commands.slots)
    hold(declaredSlotPoints, commands.slotPoints ?? [])
    hold(declaredHandlers, handlers)
    hold(declaredKeybindings, commands.keybindings ?? [])
    if (commands.contentTypes) contentTypes.value = commands.contentTypes
    isFirstListSettled.value = true
  }

  return {
    /** Settles once the lists of a read are held, or a read has failed. */
    waitForFirstList,
    /** What the when conditions of the commands read besides their target. */
    whenContext,
    commands: translatedCommands,
    slots: computed(() => declaredSlots.value?.map(translateSlot)),
    /** The handlers of shared commands and the keybindings the enabled plugins declare; undefined until the first list. */
    contributions: {
      handlers: computed(() => declaredHandlers.value?.map(translateHandler)),
      keybindings: computed(() => declaredKeybindings.value),
      slotPoints: computed(() => declaredSlotPoints.value?.map(translateSlotPoint)),
    },
    declarations: computed(() => translatedCommands.value?.map(createCommandDeclaration)),
    load: (): Promise<void> =>
      read().catch((error: unknown) => {
        isFirstListSettled.value = true
        throw error
      }),
  }
}

type DeclaredState = ReturnType<typeof createDeclaredState>

/**
 * The declared commands, reloaded by `load`, each registered with a handler that runs
 * it, writes the plugin message and opens the returned path.
 */
export function useDeclaredCommands(deps: DeclaredCommandsDeps) {
  const state = deps.state ?? createDeclaredState(deps)
  const { run, listItems } = deps
  const isListed = deps.isListed ?? (() => false)
  const hasBackend = deps.hasBackend ?? (() => true)
  let unregisterAll: readonly (() => void)[] = []

  /**
   * The declared commands a backend runs and the palette lists: those the plugin host does not list,
   * because no frontend handler is registered for them and their frontend is not loading, and only
   * for a plugin that has a backend.
   */
  const backendCommands = computed(() =>
    (state.commands.value ?? []).filter(
      (one) => hasBackend(one.pluginId) && !isListed(getPaletteId(one)),
    ),
  )

  watch(
    backendCommands,
    (commands) => {
      for (const unregister of unregisterAll) unregister()
      const { registry } = deps
      if (!registry) return
      unregisterAll = commands.map((one) =>
        registry.register(getPaletteId(one), async (invocation, on) => {
          const outcome = await run(
            one,
            toDeclaredRun(one, invocation),
            state.whenContext.whenReader,
          )
          const context = { source: { pluginId: one.pluginId, params: outcome.params } }
          if (!outcome.ok) return on.writeMessage(outcome.error, 'error', context)
          const { message, openedPath } = outcome.value
          if (message) on.writeMessage(message, 'info', context)
          if (!openedPath) return
          on.notes.openFile(openedPath, '', 'current')
          return openedPath
        }),
      )
    },
    { flush: 'sync' },
  )

  return {
    waitForFirstList: state.waitForFirstList,
    paletteCommands: computed(() =>
      createDeclaredPaletteCommands(backendCommands.value, state.whenContext, listItems),
    ),
    whenContext: state.whenContext,
    commands: state.commands,
    slots: state.slots,
    contributions: state.contributions,
    declarations: state.declarations,
    load: state.load,
  }
}

export type DeclaredCommands = ReturnType<typeof useDeclaredCommands>
