import { describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import type { VaultsState } from '@numen/plugin-sdk'
import { useVaultList } from './useVaultList'

const EMPTY_VAULTS: VaultsState = { vaults: [], current: null }
const TWO_VAULTS: VaultsState = {
  vaults: [
    { id: 'v1', name: 'One' },
    { id: 'v2', name: 'Two' },
  ],
  current: { id: 'v1', name: 'One' },
}

describe('useVaultList', () => {
  it('starts anchored at origin with null modelValue when no current vault exists', () => {
    const trigger = ref<HTMLElement | null>(null)
    const onSwitch = vi.fn()
    const list = useVaultList({
      trigger,
      getVaults: () => EMPTY_VAULTS,
      canCreate: () => false,
      onCreate: vi.fn(),
      onSwitch,
    })

    expect(list.popup.value.placement.at).toStrictEqual({ x: 0, y: 0 })
    expect(list.popup.value.placement.asking).toBe(0)
    expect(list.popup.value.modelValue).toBeNull()

    list.select('v1')
    expect(onSwitch).toHaveBeenCalledWith('v1')
  })

  it('falls back to zero coordinates and width when toggled without a trigger element', () => {
    const trigger = ref<HTMLElement | null>(null)
    const list = useVaultList({
      trigger,
      getVaults: () => TWO_VAULTS,
      canCreate: () => false,
      onCreate: vi.fn(),
      onSwitch: vi.fn(),
    })

    list.toggle()

    expect(list.isListOpen.value).toBe(true)
    expect(list.popup.value.placement.at).toStrictEqual({ x: 0, y: 0 })
    expect(list.popup.value.placement.asking).toBe(0)
  })

  it('positions the popup below the trigger element and matches its width', () => {
    const el = document.createElement('button')
    vi.spyOn(el, 'getBoundingClientRect').mockReturnValue(new DOMRect(18, 22, 140, 28))
    const trigger = ref<HTMLElement | null>(el)
    const list = useVaultList({
      trigger,
      getVaults: () => TWO_VAULTS,
      canCreate: () => false,
      onCreate: vi.fn(),
      onSwitch: vi.fn(),
    })

    list.toggle()

    expect(list.popup.value.placement.at).toStrictEqual({ x: 18, y: 50 })
    expect(list.popup.value.placement.asking).toBe(140)

    list.toggle()
    expect(list.isListOpen.value).toBe(false)
  })

  it('hangs the popup the gap of the title bar below the trigger element', () => {
    const el = document.createElement('button')
    document.body.append(el)
    document.documentElement.style.setProperty('--numen-title-bar-gap', '4px')
    vi.spyOn(el, 'getBoundingClientRect').mockReturnValue(new DOMRect(18, 0, 140, 32))
    const list = useVaultList({
      trigger: ref<HTMLElement | null>(el),
      getVaults: () => TWO_VAULTS,
      canCreate: () => false,
      onCreate: vi.fn(),
      onSwitch: vi.fn(),
    })

    try {
      list.toggle()
      expect(list.popup.value.placement.at).toStrictEqual({ x: 18, y: 36 })
    } finally {
      document.documentElement.style.removeProperty('--numen-title-bar-gap')
      el.remove()
    }
  })

  it('names a vault whose name starts with an emoji by the rest and keeps the emoji for its icon', () => {
    const list = useVaultList({
      trigger: ref<HTMLElement | null>(null),
      getVaults: () => ({
        vaults: [
          { id: 'v1', name: '📚 Library' },
          { id: 'v2', name: 'Two' },
        ],
        current: { id: 'v1', name: '📚 Library' },
        cloud: [{ id: 'c1', name: '🌾Fields', detail: '' }],
      }),
      canCreate: () => false,
      onCreate: vi.fn(),
      onSwitch: vi.fn(),
    })

    expect(list.popup.value.items.map(({ text }) => text)).toStrictEqual([
      'Library',
      'Two',
      'Fields',
    ])
    expect([...list.emojis.value]).toStrictEqual([
      ['v1', '📚'],
      ['c1', '🌾'],
    ])
  })
})
