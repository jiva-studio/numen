import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ErrorScreen from './ErrorScreen.vue'

describe('an error screen', () => {
  it('says what failed and why, and asks for another try on its button', async () => {
    const screen = mount(ErrorScreen, {
      props: {
        title: 'Numen could not start',
        text: 'Numen is not responding; retrying',
        actionLabel: 'Try again',
      },
    })

    expect(screen.get('[role="alert"]').attributes('aria-label')).toBe('Numen could not start')
    expect(screen.text()).toContain('Numen is not responding; retrying')
    await screen.get('button').trigger('click')

    expect(screen.emitted('act')).toHaveLength(1)
  })

  it('takes no tap while the try runs', async () => {
    const screen = mount(ErrorScreen, {
      props: { title: 'Numen could not start', actionLabel: 'Try again', isBusy: true },
    })

    expect(screen.get('button').attributes('disabled')).toBeDefined()
  })
})
