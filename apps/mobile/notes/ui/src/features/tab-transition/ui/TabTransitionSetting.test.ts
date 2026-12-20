import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import TabTransitionSetting from './TabTransitionSetting.vue'

describe('TabTransitionSetting', () => {
  it('selects no mode while the saved mode is unknown, so Standard can be chosen', async () => {
    const setting = mount(TabTransitionSetting, {
      props: {
        isSimple: false,
        isKnown: false,
        isBusy: false,
        error: 'Could not read the tab transition setting.',
      },
    })
    const field = setting.get<HTMLSelectElement>('select')
    expect(field.element.selectedIndex).toBe(-1)

    await field.setValue('standard')

    expect(setting.emitted('select')).toEqual([[false]])
  })
})
