import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { APPEAR_DELAY_MS } from '../model/chipTimings'
import { createTask } from '../testing/tasks'
import TasksStatus from './TasksStatus.vue'

beforeEach(() => vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'performance'] }))
afterEach(() => vi.useRealTimers())

describe('TasksStatus', () => {
  it('shows Idle until a running task has lasted the appearance delay', async () => {
    const wrapper = mount(TasksStatus, { props: { tasks: [] } })

    await wrapper.setProps({ tasks: [createTask({ id: 'a', state: 'running' })] })
    expect(wrapper.find('.tasks-status__summary').text()).toBe('Idle')

    vi.advanceTimersByTime(APPEAR_DELAY_MS)
    await flushPromises()
    expect(wrapper.find('.tasks-status__summary').text()).toBe('0 of 1')
    wrapper.unmount()
  })
})
