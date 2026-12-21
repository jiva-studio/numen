/**
 * What the services of a plugin context refuse a plugin that lacks their permission, and that no
 * path reaches a service member the table of permissions does not list.
 */
import { describe, expect, expectTypeOf, it, vi } from 'vitest'
import type { Failure, Result } from '@numen/result'
import {
  type BackgroundTaskHost,
  type BufferHost,
  type CommandsHost,
  type DropHost,
  type HostServices,
  type NoticeHost,
  type PluginEvents,
  type PluginLicenses,
  type PluginRegistrations,
  type PluginSettings,
  type PluginTabs,
  type PluginUi,
  type PluginVault,
  type PluginWork,
  type SlotHost,
  type TaskHost,
  type VaultFiles,
  type VaultNotes,
  type VaultRelations,
  type VaultTexts,
  type VaultsHost,
  type WindowHost,
  type WorkspaceHost,
} from '@numen/plugin-sdk'
import { createPluginParts } from '../context'
import { SERVICE_RULES, type RulesOf } from './servicePermissions'
import type { PluginContextHost } from '../contextHostTypes'
import { createTestContextHost, type ContextHostParts } from '../../testing/contextHost'

interface Rule {
  readonly permissions: readonly string[]
  readonly isAsync: boolean
  readonly isResult: boolean
  readonly reason: string
}

type Tree = { [key: string]: Rule | Tree }

const isRule = (value: Rule | Tree): value is Rule => Array.isArray((value as Rule).permissions)

function createFakeServices(rules: Tree): Record<string, unknown> {
  const fake: Record<string, unknown> = {}
  for (const [key, rule] of Object.entries(rules)) {
    fake[key] = isRule(rule)
      ? vi.fn(() => (rule.isAsync ? Promise.resolve([]) : { dispose: vi.fn() }))
      : createFakeServices(rule)
  }
  return fake
}

interface Leaf {
  readonly path: readonly string[]
  readonly rule: Rule
}

function listLeaves(rules: Tree, path: readonly string[] = []): Leaf[] {
  return Object.entries(rules).flatMap(([key, rule]) =>
    isRule(rule) ? [{ path: [...path, key], rule }] : listLeaves(rule, [...path, key]),
  )
}

const asTree = (rules: unknown): Tree => rules as Tree

const MANIFEST = (permissions: readonly string[]) => ({
  id: 'md.numen.sample',
  name: 'Sample',
  version: '1.0.0',
  permissions,
})

function createHost(
  fakes: Record<string, Record<string, unknown>>,
  overrides: ContextHostParts = {},
): PluginContextHost {
  const vault = fakes.vault as Record<string, never>
  const ui = fakes.ui as Record<string, never>
  const work = fakes.work as Record<string, never>
  return createTestContextHost({
    ...overrides,
    vault: {
      getNotes: () => vault.notes,
      getRelations: () => vault.relations,
      getFiles: () => vault.files,
      getTexts: () => vault.texts,
      getBuffers: () => vault.buffers,
      getVaults: () => vault.vaults,
      ...overrides.vault,
    },
    views: { drops: ui.drops as never, ...overrides.views },
    window: {
      getWorkspace: () => ui.workspace,
      getWindow: () => ui.window,
      getCommands: () => ui.commands,
      getVaultFlags: () => undefined,
      getNotices: () => ui.notices as never,
      getPicker: () => ui.picker as never,
      getDialogs: () => undefined,
      ...overrides.window,
    },
    ui: {
      commandAccess: { isListed: () => true },
      getSlots: () => ui.slots as never,
      ...overrides.ui,
    },
    work: {
      getTasks: () => work.tasks,
      getBackgroundTasks: () => work.backgroundTasks,
      getProcesses: () => work.processes,
      getLogs: () => work.logs,
      ...overrides.work,
    },
  })
}

const SERVICE_PARTS = ['vault', 'ui', 'work'] as const

function createFakes() {
  const rules: Record<string, unknown> = SERVICE_RULES
  return Object.fromEntries(
    SERVICE_PARTS.map((part) => [part, createFakeServices(asTree(rules[part]))]),
  )
}

function pick(services: unknown, path: readonly string[]): { target: unknown; key: string } {
  let target: unknown = services
  for (const step of path.slice(0, -1)) target = (target as Record<string, unknown>)[step]
  return { target, key: path[path.length - 1] ?? '' }
}

/** The arguments of a member whose wrapper in the context reads them; every other member takes two paths. */
const ARGUMENTS: Readonly<Record<string, readonly unknown[]>> = {
  'vault.buffers.track': [{ flush: async () => undefined }],
}

function call(services: HostServices, path: readonly string[]): unknown {
  const { target, key } = pick(services, path)
  return (target as Record<string, (...args: unknown[]) => unknown>)[key]?.(
    ...(ARGUMENTS[path.join('.')] ?? ['a.md', 'b.md']),
  )
}

const SERVICE_RULE_MAP: Record<string, unknown> = SERVICE_RULES

const MEMBERS = SERVICE_PARTS.flatMap((part) =>
  listLeaves(asTree(SERVICE_RULE_MAP[part])).map((leaf) => ({
    ...leaf,
    path: [part, ...leaf.path],
  })),
).filter((leaf) => leaf.rule.permissions.length > 0)

function readDenial(answer: unknown): string {
  expect(answer).toMatchObject({ ok: false, error: { error: 'permissionDenied' } })
  return (answer as { error: { message: string } }).error.message
}

const label = (path: readonly string[]) => path.join('.')

describe('every member of a service that lists a permission', () => {
  it.each(MEMBERS.map((one) => [label(one.path), one] as const))(
    'refuses %s without it and reaches the service with it',
    async (_, member) => {
      const fakes = createFakes()
      const host = createHost(fakes)
      const missing = member.rule.permissions[0] ?? ''
      const denied = createPluginParts('md.numen.sample', host, MANIFEST([]))

      const failure = member.rule.isResult
        ? await Promise.resolve(call(denied.host, member.path)).then(readDenial)
        : member.rule.isAsync
          ? await Promise.resolve()
              .then(() => call(denied.host, member.path))
              .catch((error: unknown) => error)
          : (() => {
              try {
                call(denied.host, member.path)
              } catch (error) {
                return error
              }
              return undefined
            })()
      expect(String(failure)).toContain(`lacks required permission "${missing}"`)

      const allowed = createPluginParts('md.numen.sample', host, MANIFEST(member.rule.permissions))
      const reached = call(allowed.host, member.path)
      await Promise.resolve(reached)
      const service = pick(fakes, member.path)
      expect((service.target as Record<string, unknown>)[service.key]).toHaveBeenCalled()
    },
  )
})

describe('the services of a plugin context', () => {
  it('list a permission for the members that reach the vault or act for the user', () => {
    const needs = (path: string) =>
      MEMBERS.find((one) => label(one.path) === path)?.rule.permissions

    expect(needs('vault.relations.resolveLinks')).toStrictEqual(['vault:read'])
    expect(needs('vault.vaults.getState')).toStrictEqual(['vault:read'])
    expect(needs('vault.vaults.switchTo')).toStrictEqual(['vault:manage'])
    expect(needs('vault.vaults.refreshCloud')).toStrictEqual(['vault:read'])
    expect(needs('ui.commands.run')).toStrictEqual(['vault:write'])
    expect(SERVICE_RULES.tabs.close.permissions).toStrictEqual(['vault:write'])
    expect(SERVICE_RULES.settings.getEditor.permissions).toStrictEqual([])
    expect(SERVICE_RULES.settings.onEditorChange.permissions).toStrictEqual([])
    expect(SERVICE_RULES.events.emitFileSelect.permissions).toStrictEqual(
      SERVICE_RULES.events.emitVaultChange.permissions,
    )
    expect(needs('ui.workspace.files.open')).toStrictEqual(['vault:read'])
    expect(needs('ui.drops.drop')).toStrictEqual(['vault:write'])
  })

  it('read a whole text file with vault:read and write one, and the prose of a note, with vault:write', () => {
    const needs = (path: string) =>
      MEMBERS.find((one) => label(one.path) === path)?.rule.permissions

    expect(needs('vault.files.readText')).toStrictEqual(['vault:read'])
    expect(needs('vault.files.writeText')).toStrictEqual(['vault:write'])
    expect(needs('vault.notes.writeBody')).toStrictEqual(['vault:write'])
    expect(Object.keys(SERVICE_RULES.vault.notes)).not.toContain('write')
  })

  it('leave out a member of a service the table does not list', () => {
    const notes: any = { read: vi.fn(), purge: vi.fn() }
    const host = createHost(createFakes(), {
      vault: { getNotes: () => notes },
    })
    const context = createPluginParts(
      'md.numen.sample',
      host,
      MANIFEST(['vault:read', 'vault:write']),
    )

    expect(Object.keys(context.host.vault.notes ?? {})).toStrictEqual(['read'])
  })

  it('leave out a member a host service answers to any name, such as a proxy', () => {
    const everything = new Proxy({}, { get: () => vi.fn() })
    const host = createHost(createFakes(), { vault: { getNotes: () => everything as VaultNotes } })
    const context = createPluginParts(
      'md.numen.sample',
      host,
      MANIFEST(['vault:read', 'vault:write']),
    )

    expect(Object.keys(context.host.vault.notes ?? {})).toStrictEqual(
      Object.keys(SERVICE_RULES.vault.notes),
    )
    const guardedNotes: any = context.host.vault.notes
    expect(guardedNotes.purge).toBeUndefined()
  })

  it('check a member a host service defines as a getter', async () => {
    const track = vi.fn()
    const buffers: any = { addFlushHandler: vi.fn() }
    Object.defineProperty(buffers, 'track', { get: () => track })
    const host = createHost(createFakes(), {
      vault: { getBuffers: () => buffers },
    })
    const context = createPluginParts('md.numen.sample', host, MANIFEST(['vault:read']))
    const emptyBuffer: any = {}

    expect(() => context.host.vault.buffers?.track(emptyBuffer)).toThrowError(
      'lacks required permission "vault:write" for buffers.track',
    )
    expect(track).not.toHaveBeenCalled()
  })

  it('check a service the window offers after the context was made', () => {
    const services: { vaults?: VaultsHost } = {}
    const host = createHost(createFakes(), { vault: { getVaults: () => services.vaults } })
    const context = createPluginParts('md.numen.sample', host, MANIFEST([]))
    expect(context.host.vault.vaults).toBeUndefined()

    const vaultsStub: any = {
      getState: vi.fn(),
      watch: vi.fn(),
      switchTo: vi.fn(),
    }
    services.vaults = vaultsStub
    const later = createPluginParts('md.numen.sample', host, MANIFEST([]))

    expect(() => later.host.vault.vaults?.getState()).toThrowError('vault:read')
  })

  it('lists the same members as the SDK types, no more and no fewer', () => {
    type Rules = typeof SERVICE_RULES
    expectTypeOf<keyof Rules['register']>().toEqualTypeOf<keyof PluginRegistrations>()
    expectTypeOf<keyof Rules['settings']>().toEqualTypeOf<keyof PluginSettings>()
    expectTypeOf<keyof Rules['licenses']>().toEqualTypeOf<keyof PluginLicenses>()
    expectTypeOf<keyof Rules['events']>().toEqualTypeOf<keyof PluginEvents>()
    expectTypeOf<keyof Rules['tabs']>().toEqualTypeOf<keyof PluginTabs>()
    expectTypeOf<keyof Rules['vault']>().toEqualTypeOf<keyof PluginVault>()
    expectTypeOf<keyof Rules['vault']['notes']>().toEqualTypeOf<keyof VaultNotes>()
    expectTypeOf<keyof Rules['vault']['relations']>().toEqualTypeOf<keyof VaultRelations>()
    expectTypeOf<keyof Rules['vault']['files']>().toEqualTypeOf<keyof VaultFiles>()
    expectTypeOf<keyof Rules['vault']['texts']>().toEqualTypeOf<keyof VaultTexts>()
    expectTypeOf<keyof Rules['vault']['buffers']>().toEqualTypeOf<keyof BufferHost>()
    expectTypeOf<keyof Rules['vault']['vaults']>().toEqualTypeOf<keyof VaultsHost>()
    expectTypeOf<keyof Rules['ui']>().toEqualTypeOf<Exclude<keyof PluginUi, 'mountView'>>()
    expectTypeOf<keyof Rules['ui']['workspace']>().toEqualTypeOf<keyof WorkspaceHost>()
    expectTypeOf<keyof Rules['ui']['window']>().toEqualTypeOf<keyof WindowHost>()
    expectTypeOf<keyof Rules['ui']['commands']>().toEqualTypeOf<keyof CommandsHost>()
    expectTypeOf<keyof Rules['ui']['slots']>().toEqualTypeOf<keyof SlotHost>()
    expectTypeOf<keyof Rules['ui']['notices']>().toEqualTypeOf<keyof NoticeHost>()
    expectTypeOf<keyof Rules['ui']['drops']>().toEqualTypeOf<keyof DropHost>()
    expectTypeOf<keyof Rules['work']>().toEqualTypeOf<keyof PluginWork>()
    expectTypeOf<keyof Rules['work']['tasks']>().toEqualTypeOf<keyof TaskHost>()
    expectTypeOf<keyof Rules['work']['backgroundTasks']>().toEqualTypeOf<keyof BackgroundTaskHost>()
  })

  it('takes the async flag of a rule from the type of the member', () => {
    type SyncRule = typeof SERVICE_RULES.vault.buffers.track
    type AsyncRule = typeof SERVICE_RULES.vault.notes.read
    type Fits<Rule, Member> = [Rule] extends [RulesOf<Member>[keyof Member]] ? true : false

    expectTypeOf<Fits<SyncRule, { read(): Promise<string> }>>().toEqualTypeOf<false>()
    expectTypeOf<Fits<SyncRule, { read(): Promise<string> | string }>>().toEqualTypeOf<false>()
    expectTypeOf<Fits<AsyncRule, { peek(): string }>>().toEqualTypeOf<false>()
    expectTypeOf<Fits<AsyncRule, { read(): Promise<string> }>>().toEqualTypeOf<true>()
    expectTypeOf<Fits<SyncRule, { peek(): string }>>().toEqualTypeOf<true>()
  })

  it('takes the result rule of a member that answers a Result whose failure can be a refusal', () => {
    type ResultRule = typeof SERVICE_RULES.vault.texts.createEdit
    type Fits<Rule, Member> = [Rule] extends [RulesOf<Member>[keyof Member]] ? true : false
    type Denied = Promise<Result<null, Failure<'permissionDenied'>>>

    expectTypeOf<Fits<ResultRule, { open(): Denied }>>().toEqualTypeOf<true>()
    expectTypeOf<Fits<ResultRule, { open(): Promise<Result<null>> }>>().toEqualTypeOf<false>()
    expectTypeOf<Fits<ResultRule, { open(): Promise<string> }>>().toEqualTypeOf<false>()
  })

  it('rejects, and never throws, from every member whose type returns a promise', async () => {
    const asyncMembers = MEMBERS.filter((one) => one.rule.isAsync)
    expect(asyncMembers.length).toBeGreaterThan(0)
    for (const member of asyncMembers) {
      const denied = createPluginParts('md.numen.sample', createHost(createFakes()), MANIFEST([]))
      let returned: unknown
      expect(() => (returned = call(denied.host, member.path)), label(member.path)).not.toThrow()
      await expect(returned, label(member.path)).rejects.toThrowError('lacks required permission')
    }
  })

  it('states why a member needs no permission', () => {
    const free = SERVICE_PARTS.flatMap((part) => listLeaves(asTree(SERVICE_RULE_MAP[part]))).filter(
      (leaf) => leaf.rule.permissions.length === 0,
    )

    expect(free.length).toBeGreaterThan(0)
    expect(free.filter((leaf) => leaf.rule.reason.trim() === '').map((l) => l.path)).toStrictEqual(
      [],
    )
  })

  it('check a property a host service defines, such as the opening path', () => {
    const openingPath = { value: 'Notes/Example.md' }
    const fakes = createFakes()
    Object.assign(fakes.ui?.workspace as object, {
      window: { openingPath, isReady: { value: true } },
    })
    const host = createHost(fakes)

    const denied = createPluginParts('md.numen.sample', host, MANIFEST([]))
    const allowed = createPluginParts('md.numen.sample', host, MANIFEST(['vault:read']))

    expect(() => denied.host.ui.workspace?.window.openingPath).toThrowError('vault:read')
    expect(denied.host.ui.workspace?.window.isReady.value).toBe(true)
    expect(allowed.host.ui.workspace?.window.openingPath).toBe(openingPath)
    expect(Object.keys(allowed.host.ui.workspace?.window ?? {})).toContain('openingPath')
  })
})

describe('the subscriptions of a plugin', () => {
  const createContext = () =>
    createPluginParts('md.numen.sample', createHost(createFakes()), MANIFEST([]))
  const createSubscriptions = () => createContext().plugin.identity.subscriptions

  it('cannot be spliced, popped, shifted or reassigned', () => {
    const subscriptions: any = createSubscriptions()
    const dispose = vi.fn()
    ;(subscriptions.push as (...a: unknown[]) => void)({ dispose })

    expect(subscriptions.splice).toBeUndefined()
    expect(subscriptions.pop).toBeUndefined()
    expect(subscriptions.shift).toBeUndefined()
    expect(() => {
      subscriptions.length = 0
    }).toThrowError()
    expect(() => {
      subscriptions.push = () => 0
    }).toThrowError()
    expect(subscriptions.length).toBe(1)
  })

  it('still releases what the plugin added when the host disposes them', () => {
    const context = createContext()
    const first = vi.fn()
    const second = vi.fn()
    context.plugin.identity.subscriptions.push({ dispose: first }, { dispose: second })

    context.subscriptions.disposeAll()

    expect(first).toHaveBeenCalledOnce()
    expect(second).toHaveBeenCalledOnce()
    expect(context.plugin.identity.subscriptions.length).toBe(0)
  })
})

describe('running a command of the application', () => {
  const target = { path: 'notes/Pear rows.md', title: 'Pear rows', type: 'note' }

  const setUp = (permissions: readonly string[], isListed = true) => {
    const fakes = createFakes()
    const host = createHost(fakes, { ui: { commandAccess: { isListed: () => isListed } } })
    const { host: services } = createPluginParts('md.numen.sample', host, MANIFEST(permissions))
    const run = (command: string, values: Readonly<Record<string, string>> = { kind: 'plex' }) =>
      Promise.resolve()
        .then(() => services.ui.commands!.run(command, target as never, undefined, values))
        .then(() => undefined)
        .catch((error: unknown) => String(error))
    const getReachedCommands = () =>
      (fakes.ui as { commands: { run: ReturnType<typeof vi.fn> } }).commands.run.mock.calls.map(
        (one) => one[0],
      )
    return { run, getReachedCommands }
  }

  it('lets a plugin that may only read show a note in the plex', async () => {
    const { run, getReachedCommands } = setUp(['vault:read'])

    const refusal = await run('app:file.reveal')

    expect(refusal).toBeUndefined()
    expect(getReachedCommands()).toStrictEqual(['app:file.reveal'])
  })

  it('lets a plugin that may only read open the settings, which moves a view', async () => {
    const { run, getReachedCommands } = setUp(['vault:read'])

    const refusal = await run('app:settings.open', {})

    expect(refusal).toBeUndefined()
    expect(getReachedCommands()).toStrictEqual(['app:settings.open'])
  })

  it('refuses a plugin that may only read a command of the application that changes the vault', async () => {
    const { run, getReachedCommands } = setUp(['vault:read'])

    const refusal = await run('app:vault.create')

    expect(refusal).toContain('lacks required permission "vault:write"')
    expect(getReachedCommands()).toStrictEqual([])
  })

  it('refuses a plugin that may only read a command that a slot lists and that changes notes', async () => {
    const { run, getReachedCommands } = setUp(['vault:read'])

    const refusal = await run('app:note.rename')

    expect(refusal).toContain('lacks required permission "vault:write"')
    expect(getReachedCommands()).toStrictEqual([])
  })

  it('refuses a plugin that may only read a command no slot lists and the short list lacks, whatever it does', async () => {
    const { run, getReachedCommands } = setUp(['vault:read'], false)

    const refusal = await run('app:note.rename')

    expect(refusal).toContain('Error:')
    expect(getReachedCommands()).toStrictEqual([])
  })

  it('still lets a plugin that may write run a command that changes notes', async () => {
    const { run, getReachedCommands } = setUp(['vault:read', 'vault:write'])

    const refusal = await run('app:note.rename')

    expect(refusal).toBeUndefined()
    expect(getReachedCommands()).toStrictEqual(['app:note.rename'])
  })

  it('lets a plugin that may write make a note from its own button, with no slot listing it', async () => {
    const { run, getReachedCommands } = setUp(['vault:read', 'vault:write'], false)

    const refusal = await run('app:note.create', {})

    expect(refusal).toBeUndefined()
    expect(getReachedCommands()).toStrictEqual(['app:note.create'])
  })

  it('refuses a plugin with no vault permission a command that only shows a note', async () => {
    const { run, getReachedCommands } = setUp([])

    const refusal = await run('app:file.reveal')

    expect(refusal).toContain('lacks required permission')
    expect(getReachedCommands()).toStrictEqual([])
  })

  it('names the commands that need only reading in the explanation of the permission', () => {
    const { reason } = SERVICE_RULES.ui.commands.run

    expect(reason).toContain('vault:read')
    expect(reason).toContain('app:file.reveal')
    expect(reason).toContain('app:settings.open')
  })
})
