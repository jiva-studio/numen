import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import HomeNotice from './HomeNotice.vue'

describe('the notice of the screen', () => {
  it('says what went wrong and is put away by a tap', async () => {
    const notice = mount(HomeNotice, { props: { text: 'Could not reach the sync server' } })
    expect(notice.get('[role="alert"]').text()).toBe('Could not reach the sync server')
    await notice.get('button[aria-label="Dismiss"]').trigger('click')
    expect(notice.emitted('dismiss')).toHaveLength(1)
  })

  it('draws nothing without a text', () => {
    expect(
      mount(HomeNotice, { props: { text: '' } })
        .find('[role="alert"]')
        .exists(),
    ).toBe(false)
  })
})
