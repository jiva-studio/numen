import { describe, expect, it } from 'vitest'
import { createNavigationStack } from './navigationStack'

describe('createNavigationStack', () => {
  it('has only the screens pushed on it, and back leads through them', () => {
    const stack = createNavigationStack<string>()
    expect([stack.top.value, stack.depth.value]).toEqual([null, 0])
    stack.push('settings')
    stack.push('subscription')
    expect([stack.top.value, stack.depth.value]).toEqual(['subscription', 2])

    stack.back()
    expect(stack.top.value).toBe('settings')
    stack.back()
    expect([stack.top.value, stack.depth.value]).toEqual([null, 0])
  })

  it('leaves the screen in front when it is opened again, and opens an earlier one once more', () => {
    const stack = createNavigationStack<{ path: string }>((one, other) => one.path === other.path)
    stack.push({ path: 'A.md' })
    stack.push({ path: 'A.md' })
    expect(stack.depth.value).toBe(1)

    stack.push({ path: 'B.md' })
    stack.push({ path: 'A.md' })
    expect(stack.depth.value).toBe(3)
  })

  it('leads past a screen another one replaced', () => {
    const stack = createNavigationStack<string>()
    stack.push('account')
    stack.push('words')
    stack.replace('check')
    expect(stack.top.value).toBe('check')

    stack.back()

    expect(stack.top.value).toBe('account')
  })

  it('calls the listener on back and not on pop, before the screen is removed', () => {
    const stack = createNavigationStack<string>()
    const left: (string | null)[] = []
    const stop = stack.onBack(() => left.push(stack.top.value))
    for (const screen of ['account', 'words', 'check']) stack.push(screen)

    stack.pop()
    stack.back()
    stop()
    stack.back()

    expect(left).toEqual(['words'])
  })

  it('changes the screens under the one in front too', () => {
    const stack = createNavigationStack<string>()
    stack.push('A.md')
    stack.push('B.md')

    stack.update((path) => `Notes/${path}`)

    expect(stack.top.value).toBe('Notes/B.md')
    stack.back()
    expect(stack.top.value).toBe('Notes/A.md')
  })
})
