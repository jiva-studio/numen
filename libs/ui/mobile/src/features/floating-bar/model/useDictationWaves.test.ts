import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { defineComponent, ref } from 'vue'
import { createManualClock } from '@/shared/fixtures/clock'
import { TALLEST } from '../lib/waves'
import { useDictationWaves } from './useDictationWaves'

describe('the still wave in reduced motion', () => {
  it('stays visible in silence and follows the loudness of the voice', () => {
    const level = ref(0)
    const { clock } = createManualClock()
    const model = mount(
      defineComponent({
        setup: () => useDictationWaves(ref(null), { getLevel: () => level.value, clock }),
        render: () => null,
      }),
    )
    const silence = model.vm.stillHeight
    expect(silence).toBeGreaterThan(0)
    level.value = 0.5
    expect(model.vm.stillHeight).toBeGreaterThan(silence)
    expect(model.vm.stillHeight).toBe(TALLEST / 2)
    level.value = 1
    expect(model.vm.stillHeight).toBe(TALLEST)
    level.value = 0
    expect(model.vm.stillHeight).toBe(silence)
    model.unmount()
  })
})
