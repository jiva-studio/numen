import { expect, it, vi } from 'vitest'
import { effectScope, shallowRef } from 'vue'
import { setVisibility } from '@/shared/testing/screen'
import { useChatDays } from './useChatDays'

it('updates day headings at midnight and on return to the app', () => {
  const scope = effectScope()
  const now = new Date(2026, 3, 14, 23, 59, 59)
  const at = now.toISOString()
  const page = shallowRef({
    chats: [
      {
        chatId: 'garden',
        title: 'Garden',
        createdAt: at,
        lastMessageAt: at,
        lastModifiedAt: at,
        sourceRevision: 1,
      },
    ],
    revision: 1,
    nextCursor: '',
  })
  vi.useFakeTimers({ toFake: ['Date', 'setTimeout', 'clearTimeout'], now })
  try {
    const days = scope.run(() => useChatDays(page))!
    expect(days.value[0]?.name).toBe('Today')
    vi.advanceTimersByTime(1000)
    expect(days.value[0]?.name).toBe('Yesterday')

    setVisibility('hidden')
    expect(vi.getTimerCount()).toBe(0)
    vi.setSystemTime(new Date(2026, 3, 16, 12))
    setVisibility('visible')
    expect(days.value[0]?.name).toMatch(/^Tuesday,? 14 April$/)
    scope.stop()
    expect(vi.getTimerCount()).toBe(0)
  } finally {
    scope.stop()
    vi.useRealTimers()
    setVisibility('visible')
  }
})
