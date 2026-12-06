/** The start scope proxies for plugin context and host services during one plugin start. */
import { describe, expect, it, vi } from 'vitest'
import type { Disposable } from '@numen/plugin-sdk'
import type { PluginParts } from '../host'
import { createStartScope } from './startContext'

const SYMBOL_KEY = Symbol('onChange')

interface TestParts {
  readonly plugin: {
    readonly version: string
    readonly extra: null
    readonly frozenGroup: { readonly run: () => Disposable }
    readonly identity: {
      readonly id: string
      readonly subscriptions: Disposable[]
      readonly tags: string[]
    }
    readonly register: {
      readonly addCommand: (name: string) => Disposable
    }
    readonly events: {
      readonly onChange: (cb: () => void) => Disposable
      readonly soonChange: () => Disposable
      readonly online: () => Disposable
      readonly [SYMBOL_KEY]: () => Disposable
      readonly subscriptions: string
    }
    readonly '': {
      readonly run: () => Disposable
    }
  }
  readonly host: {
    readonly ui: {
      readonly items: string[]
      readonly commands: {
        readonly label: string
        readonly watch: () => Disposable
        readonly getNull: () => null
        readonly getPrimitive: () => string
        readonly getPlain: () => { readonly dispose: string }
        readonly fixedFn: () => Disposable
      }
      readonly inherited: {
        readonly watch: () => Disposable
      }
      readonly configurableNonWritable: {
        readonly watch: () => Disposable
      }
      readonly nonConfigurableWritable: {
        readonly watch: () => Disposable
      }
    }
  }
}

function createDisposable() {
  return { dispose: vi.fn() }
}

function createFixtureParts() {
  const subscriptions: Disposable[] = []
  const rawTags = ['a']
  const rawItems = ['x']

  const commandFn = vi.fn(() => createDisposable())
  const onChangeFn = vi.fn(() => createDisposable())
  const soonChangeFn = vi.fn(() => createDisposable())
  const onlineFn = vi.fn(() => createDisposable())
  const symbolFn = vi.fn(() => createDisposable())
  const emptyGroupRunFn = vi.fn(() => createDisposable())
  const watchFn = vi.fn(() => createDisposable())
  const fixedFn = vi.fn(() => createDisposable())
  const inheritedWatchFn = vi.fn(() => createDisposable())
  const configurableWatchFn = vi.fn(() => createDisposable())
  const writableWatchFn = vi.fn(() => createDisposable())

  const commands = {
    label: 'cmd',
    watch: watchFn,
    getNull: () => null,
    getPrimitive: () => 'ok',
    getPlain: () => ({ dispose: 'not-a-fn' }),
  } as unknown as TestParts['host']['ui']['commands']
  Object.defineProperty(commands, 'fixedFn', {
    value: fixedFn,
    configurable: false,
    writable: false,
    enumerable: true,
  })

  const inherited = Object.create({
    watch: inheritedWatchFn,
  }) as TestParts['host']['ui']['inherited']

  const configurableNonWritable = {} as TestParts['host']['ui']['configurableNonWritable']
  Object.defineProperty(configurableNonWritable, 'watch', {
    value: configurableWatchFn,
    configurable: true,
    writable: false,
    enumerable: true,
  })

  const nonConfigurableWritable = {} as TestParts['host']['ui']['nonConfigurableWritable']
  Object.defineProperty(nonConfigurableWritable, 'watch', {
    value: writableWatchFn,
    configurable: false,
    writable: true,
    enumerable: true,
  })

  const frozenGroup = { run: vi.fn(() => createDisposable()) }

  const plugin = {
    version: '1.0',
    extra: null,
    identity: {
      id: 'org.example.harbor',
      subscriptions,
      tags: rawTags,
    },
    register: {
      addCommand: commandFn,
    },
    events: {
      onChange: onChangeFn,
      soonChange: soonChangeFn,
      online: onlineFn,
      [SYMBOL_KEY]: symbolFn,
      subscriptions: 'not-an-array',
    },
    '': {
      run: emptyGroupRunFn,
    },
  } as unknown as TestParts['plugin']
  Object.defineProperty(plugin, 'frozenGroup', {
    value: frozenGroup,
    configurable: false,
    writable: false,
    enumerable: true,
  })

  const host: TestParts['host'] = {
    ui: {
      items: rawItems,
      commands,
      inherited,
      configurableNonWritable,
      nonConfigurableWritable,
    },
  }

  return {
    parts: { plugin, host } as unknown as PluginParts,
    subscriptions,
    rawTags,
    rawItems,
    frozenGroup,
    fixedFn,
    spies: {
      commandFn,
      onChangeFn,
      soonChangeFn,
      onlineFn,
      symbolFn,
      emptyGroupRunFn,
      watchFn,
      inheritedWatchFn,
      configurableWatchFn,
      writableWatchFn,
    },
  }
}

describe('createStartScope', () => {
  it('blocks register and /^on[A-Z]/ calls after cancel while still running non-registration calls', () => {
    const fixture = createFixtureParts()
    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    scope.cancel()
    expect(scope.isCancelled()).toBe(true)

    const regResult = wrapped.plugin.register.addCommand('open')
    expect(regResult.dispose()).toBeUndefined()
    expect(fixture.spies.commandFn).not.toHaveBeenCalled()

    const onResult = wrapped.plugin.events.onChange(() => undefined)
    expect(onResult.dispose()).toBeUndefined()
    expect(fixture.spies.onChangeFn).not.toHaveBeenCalled()

    const soonResult = wrapped.plugin.events.soonChange()
    expect(fixture.spies.soonChangeFn).toHaveBeenCalledTimes(1)
    expect(soonResult.dispose).toHaveBeenCalledTimes(1)

    const onlineResult = wrapped.plugin.events.online()
    expect(fixture.spies.onlineFn).toHaveBeenCalledTimes(1)
    expect(onlineResult.dispose).toHaveBeenCalledTimes(1)

    const symbolResult = wrapped.plugin.events[SYMBOL_KEY]()
    expect(fixture.spies.symbolFn).toHaveBeenCalledTimes(1)
    expect(symbolResult.dispose).toHaveBeenCalledTimes(1)

    const emptyGroupResult = wrapped.plugin[''].run()
    expect(fixture.spies.emptyGroupRunFn).toHaveBeenCalledTimes(1)
    expect(emptyGroupResult.dispose).toHaveBeenCalledTimes(1)
  })

  it('ignores non-disposable return values from wrapped calls before and after cancel', () => {
    const fixture = createFixtureParts()
    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    expect(wrapped.host.ui.commands.getNull()).toBeNull()
    expect(wrapped.host.ui.commands.getPrimitive()).toBe('ok')
    expect(wrapped.host.ui.commands.getPlain()).toStrictEqual({ dispose: 'not-a-fn' })

    expect(() => scope.cancel()).not.toThrow()
    expect(wrapped.host.ui.commands.getNull()).toBeNull()
    expect(wrapped.host.ui.commands.getPrimitive()).toBe('ok')
    expect(wrapped.host.ui.commands.getPlain()).toStrictEqual({ dispose: 'not-a-fn' })
  })

  it('respects property descriptors across inherited, configurable, writable, and non-replaceable members', () => {
    const fixture = createFixtureParts()
    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    const dInherited = wrapped.host.ui.inherited.watch()
    const dConfigurable = wrapped.host.ui.configurableNonWritable.watch()
    const dWritable = wrapped.host.ui.nonConfigurableWritable.watch()

    expect(wrapped.host.ui.commands.label).toBe('cmd')
    expect(wrapped.host.ui.commands.fixedFn).toBe(fixture.fixedFn)
    expect(wrapped.plugin.frozenGroup).toBe(fixture.frozenGroup)
    expect(wrapped.plugin.version).toBe('1.0')
    expect(wrapped.plugin.extra).toBeNull()

    scope.cancel()

    expect(dInherited.dispose).toHaveBeenCalledTimes(1)
    expect(dConfigurable.dispose).toHaveBeenCalledTimes(1)
    expect(dWritable.dispose).toHaveBeenCalledTimes(1)
  })

  it('caches wrapped groups and services and leaves non-subscription arrays and non-array subscriptions raw', () => {
    const fixture = createFixtureParts()
    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    expect(wrapped.host.ui).toBe(wrapped.host.ui)
    expect(wrapped.host.ui.commands).toBe(wrapped.host.ui.commands)
    expect(wrapped.host.ui.items).toBe(fixture.rawItems)
    expect(wrapped.plugin.identity.tags).toBe(fixture.rawTags)
    expect(wrapped.plugin.events.subscriptions).toBe('not-an-array')
  })

  it('removes only start-pushed disposables from subscriptions on cancel and clears tracked disposables', () => {
    const fixture = createFixtureParts()
    const preExisting = createDisposable()
    fixture.subscriptions.push(preExisting)

    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    const pushed = createDisposable()
    wrapped.plugin.identity.subscriptions.push(pushed)
    expect(wrapped.plugin.identity.subscriptions.length).toBe(2)

    scope.cancel()

    expect(pushed.dispose).toHaveBeenCalledTimes(1)
    expect(preExisting.dispose).not.toHaveBeenCalled()
    expect(fixture.subscriptions).toStrictEqual([preExisting])

    scope.cancel()
    expect(pushed.dispose).toHaveBeenCalledTimes(1)
  })

  it('passes everything through and releases tracked state once end has run', () => {
    const fixture = createFixtureParts()
    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    const beforeEndService = wrapped.host.ui.commands.watch()
    const beforeEndSub = createDisposable()
    wrapped.plugin.identity.subscriptions.push(beforeEndSub)

    scope.end()
    const spliceSpy = vi.spyOn(fixture.subscriptions, 'splice')

    const afterEndService = wrapped.host.ui.commands.watch()
    const afterEndSub = createDisposable()
    wrapped.plugin.identity.subscriptions.push(afterEndSub)

    scope.cancel()

    expect(scope.isCancelled()).toBe(false)
    expect(beforeEndService.dispose).not.toHaveBeenCalled()
    expect(beforeEndSub.dispose).not.toHaveBeenCalled()
    expect(afterEndService.dispose).not.toHaveBeenCalled()
    expect(afterEndSub.dispose).not.toHaveBeenCalled()
    expect(spliceSpy).not.toHaveBeenCalled()
    expect(fixture.subscriptions).toStrictEqual([beforeEndSub, afterEndSub])
  })

  it('stops treating the scope as cancelled if end is called after cancel', () => {
    const fixture = createFixtureParts()
    const scope = createStartScope()
    const wrapped = scope.wrapParts(fixture.parts) as unknown as TestParts

    scope.cancel()
    expect(scope.isCancelled()).toBe(true)

    scope.end()
    expect(scope.isCancelled()).toBe(false)

    const regResult = wrapped.plugin.register.addCommand('after-end')
    expect(fixture.spies.commandFn).toHaveBeenCalledTimes(1)
    expect(regResult.dispose).not.toHaveBeenCalled()
  })
})
