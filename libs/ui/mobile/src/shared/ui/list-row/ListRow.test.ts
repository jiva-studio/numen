import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ListRow from './ListRow.vue'

const mountRow = (props: Partial<InstanceType<typeof ListRow>['$props']> = {}) =>
  mount(ListRow, {
    props: { title: 'Tomatoes', meta: 'Beds', absentLabel: 'Not downloaded', ...props },
  })

describe('a row', () => {
  it('shows its title and its quieter line', () => {
    const row = mountRow()
    expect(row.text()).toContain('Tomatoes')
    expect(row.text()).toContain('Beds')
  })

  it('opens when it is tapped', async () => {
    const row = mountRow()
    await row.trigger('click')
    expect(row.emitted('open')).toHaveLength(1)
  })

  it('labels the not-downloaded mark', () => {
    expect(mountRow({ isAbsent: true }).find('[aria-label="Not downloaded"]').exists()).toBe(true)
  })

  it('says nothing of the device when it is there', () => {
    expect(mountRow().find('[aria-label="Not downloaded"]').exists()).toBe(false)
  })

  it('shows its detail and then its time at its end', () => {
    const row = mountRow({ detail: 'Beds', when: '4 March' })
    expect(row.get('.list-row__end').text()).toBe('Beds · 4 March')
  })

  it('shows a detail or a time alone with no dot', () => {
    expect(mountRow({ detail: 'Beds' }).get('.list-row__end').text()).toBe('Beds')
    expect(mountRow({ when: '09:05' }).get('.list-row__end').text()).toBe('09:05')
  })

  it('has nothing at its end without a detail and a time', () => {
    expect(mountRow().find('.list-row__end').exists()).toBe(false)
  })

  it('draws no quieter line when it has none', () => {
    expect(mountRow({ meta: '' }).find('.list-row__meta').exists()).toBe(false)
  })
})
