/** The listeners of a note: the same functions every time, each reporting the id of its note. */
import { nextTick, reactive } from 'vue'
import { describe, expect, it, vi } from 'vitest'
import { useNodeHandlers, type NodeReports } from './useNodeHandlers'

const createReports = () =>
  ({
    activate: vi.fn(),
    show: vi.fn(),
    reach: vi.fn(),
    ask: vi.fn(),
    openMenu: vi.fn(),
    setAttention: vi.fn(),
  }) satisfies NodeReports

describe('the listeners of a note', () => {
  it('stay the same functions for one note, and differ between notes', () => {
    const getListeners = useNodeHandlers(createReports())

    expect(getListeners('a')).toBe(getListeners('a'))
    expect(getListeners('a')).not.toBe(getListeners('b'))
  })

  it('report the id of the note they belong to', () => {
    const reports = createReports()
    const getListeners = useNodeHandlers(reports)

    getListeners('a').activate()
    getListeners('b').setAttention(true)

    expect(reports.activate).toHaveBeenCalledWith('a')
    expect(reports.setAttention).toHaveBeenCalledWith('b', true)
  })

  it('are created again when the note returns to the frame, and reused while it is in the frame', async () => {
    const live = reactive({ ids: ['a', 'b'] })
    const getListeners = useNodeHandlers(createReports(), () => live.ids)
    const first = getListeners('a')
    const other = getListeners('b')

    live.ids = ['b']
    await nextTick()
    expect(getListeners('b')).toBe(other)

    live.ids = ['a', 'b']
    await nextTick()
    expect(getListeners('a')).not.toBe(first)
  })
})
