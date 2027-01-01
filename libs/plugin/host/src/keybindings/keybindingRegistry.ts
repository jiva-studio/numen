/**
 * The keys of a window: the keybindings of the application and of the plugins, as they are matched
 * against a key event. An owner registers its keybindings and unregisters them with itself.
 *
 * A user choice wins where its command is available. Among the defaults of a key whose condition holds,
 * the winner is the one whose condition reads
 * the most variables (a condition of none, or an empty one, reads none), then one of the application
 * over one of a plugin. Application bindings keep their declaration order. Plugin bindings take the
 * lowest full command id, then the lowest plugin id. A different run under an equally specific
 * condition is a conflict, reported once.
 */
import { computed, shallowRef } from 'vue'
import type { WhenCondition, WhenValues, WhenReader } from '../when'
import { APP_COMMAND_OWNER, formatCommandId } from '../commandId'
import { getPhysicalChord, isKeyEvent, parseKey, type ParsedKey } from './parseKey'

/** A keybinding as a manifest or the application declares it. */
export interface KeybindingSource {
  readonly key: string
  readonly command: string
  readonly values?: Readonly<Record<string, string>> | undefined
  readonly when?: string | undefined
}

/** A user choice replaces the shortcuts of this run. An empty key removes them. */
export interface UserKeybinding extends KeybindingSource {
  readonly owner: string
}

/** A keybinding as the registry holds it: the key read once, and the id of the command in full. */
export interface Keybinding {
  readonly isUser?: true
  readonly owner: string
  readonly key: string
  readonly parsed: ParsedKey
  readonly command: string
  readonly values: Readonly<Record<string, string>>
  readonly when: string
  readonly condition: WhenCondition
}

interface KeybindingRegistryDeps {
  readonly isMac: () => boolean
  readonly whenReader: WhenReader
  readonly report?: ((owner: string, message: string) => void) | undefined
}

export interface KeybindingRegistry {
  /** Registers the keybindings of the owner, in place of those it registered before. */
  register(owner: string, sources: readonly KeybindingSource[]): void
  unregister(owner: string): void
  listDefaults(): readonly Keybinding[]
  setUserBindings(sources: readonly UserKeybinding[]): void
  /**
   * The keybinding the event runs, or undefined. Only a keybinding whose condition holds over the
   * context, and that `canRun` accepts if given, is a candidate. It changes nothing: the caller decides
   * whether to prevent the default of the event.
   */
  match(
    event: KeyboardEvent,
    context: WhenValues,
    canRun?: (keybinding: Keybinding) => boolean,
  ): Keybinding | undefined
  readonly getKeyFor: (
    command: string,
    values?: Readonly<Record<string, string>>,
  ) => string | undefined
}

const getValuesKey = (values: Readonly<Record<string, string>>): string =>
  JSON.stringify(Object.entries(values).sort(([a], [b]) => a.localeCompare(b)))

/** The same command may have different owners, arguments and conditions. */
export function getKeybindingId(source: UserKeybinding): string {
  return JSON.stringify([
    source.owner,
    source.command,
    getValuesKey(source.values ?? {}),
    source.when ?? '',
  ])
}

const isSameRun = (a: Keybinding, b: Keybinding): boolean =>
  a.command === b.command && getValuesKey(a.values) === getValuesKey(b.values)

const getSpecificity = (one: Keybinding): number => one.condition.names.length

function isStronger(a: Keybinding, b: Keybinding): boolean {
  const byCondition = getSpecificity(a) - getSpecificity(b)
  if (byCondition !== 0) return byCondition > 0
  if (a.owner === APP_COMMAND_OWNER) return b.owner !== APP_COMMAND_OWNER
  if (b.owner === APP_COMMAND_OWNER) return false
  if (a.command !== b.command) return a.command < b.command
  return a.owner < b.owner
}

type Report = (owner: string, message: string) => void

function createReport(sink: Report | undefined): Report {
  const reported = new Set<string>()
  return (owner, message) => {
    const key = `${owner}\n${message}`
    if (reported.has(key)) return
    reported.add(key)
    sink?.(owner, message)
  }
}

function readKeybinding(
  owner: string,
  source: KeybindingSource,
  env: { readonly whenReader: WhenReader; readonly report: Report },
): Keybinding | undefined {
  const parsed = parseKey(source.key)
  if (!parsed) {
    env.report(owner, `keybindings: the key "${source.key}" cannot be read`)
    return undefined
  }
  const when = source.when ?? ''
  const condition = env.whenReader.read(when)
  if (!condition.ok) {
    env.report(
      owner,
      `keybindings: the condition "${when}" of "${source.key}" cannot be read: ${condition.error}`,
    )
    return undefined
  }
  return {
    owner,
    key: source.key,
    parsed,
    command: source.command.includes(':') ? source.command : formatCommandId(owner, source.command),
    values: source.values ?? {},
    when,
    condition: condition.value,
  }
}

function reportConflict(winner: Keybinding, others: readonly Keybinding[], report: Report): void {
  const rivals = others.filter(
    (one) => getSpecificity(one) === getSpecificity(winner) && !isSameRun(one, winner),
  )
  if (rivals.length === 0) return
  const names = rivals
    .map((one) => `${one.command} (${one.owner})`)
    .sort()
    .join(', ')
  report(
    winner.owner,
    `keybindings: the key "${winner.key}" is bound to ${winner.command} and to ${names} under conditions of the same width; ${winner.command} wins`,
  )
}

interface KeybindingHints {
  readonly user: readonly Keybinding[]
  readonly suggested: readonly Keybinding[]
  readonly isMac: boolean
}

function getHint(
  command: string,
  values: Readonly<Record<string, string>>,
  { user, suggested, isMac }: KeybindingHints,
): string | undefined {
  const key = getValuesKey(values)
  const isRun = (one: Keybinding) => one.command === command && getValuesKey(one.values) === key
  const choice = user.find(isRun)
  if (choice) return choice.key
  const isTaken = (one: Keybinding) =>
    user.some(
      (other) =>
        one.when === other.when &&
        getPhysicalChord(one.parsed, isMac) === getPhysicalChord(other.parsed, isMac),
    )
  return suggested.find((one) => isRun(one) && !isTaken(one))?.key
}

export function createKeybindingRegistry(deps: KeybindingRegistryDeps): KeybindingRegistry {
  const { isMac, whenReader } = deps
  const defaults = shallowRef<readonly Keybinding[]>([])
  const overrides = shallowRef<readonly UserKeybinding[]>([])
  const report = createReport(deps.report)
  const user = computed(() =>
    overrides.value.flatMap((source) => {
      if (!source.key) return []
      const binding = readKeybinding(source.owner, source, { whenReader, report })
      return binding ? [{ ...binding, isUser: true as const }] : []
    }),
  )
  const suggested = computed(() => {
    const replaced = new Set(overrides.value.map(getKeybindingId))
    return defaults.value.filter((one) => !replaced.has(getKeybindingId(one)))
  })

  return {
    register: (owner, sources) => {
      const added = sources.flatMap(
        (source) => readKeybinding(owner, source, { whenReader, report }) ?? [],
      )
      defaults.value = [...defaults.value.filter((one) => one.owner !== owner), ...added]
    },
    unregister: (owner) => {
      defaults.value = defaults.value.filter((one) => one.owner !== owner)
      overrides.value = overrides.value.filter((one) => one.owner !== owner)
    },
    listDefaults: () => defaults.value,
    setUserBindings: (sources) => {
      if (JSON.stringify(sources) === JSON.stringify(overrides.value)) return
      overrides.value = sources
    },
    match: (event, context, canRun) => {
      const isMacNow = isMac()
      const isMatch = (one: Keybinding) =>
        isKeyEvent(one.parsed, event, isMacNow) &&
        one.condition.evaluate(context) &&
        (canRun?.(one) ?? true)
      const chosen = user.value.find(isMatch)
      if (chosen) return chosen
      const candidates = suggested.value.filter(isMatch)
      const winner = candidates.reduce<Keybinding | undefined>(
        (best, one) => (best === undefined || isStronger(one, best) ? one : best),
        undefined,
      )
      if (winner) reportConflict(winner, candidates, report)
      return winner
    },
    getKeyFor: (command, values = {}) =>
      getHint(command, values, { user: user.value, suggested: suggested.value, isMac: isMac() }),
  }
}
