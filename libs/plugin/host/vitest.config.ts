import { defineConfig } from 'vitest/config'
import { UNIT_TESTS } from '@numen/plugin-sdk/vitest'

export default defineConfig({
  test: {
    ...UNIT_TESTS,
    include: ['src/**/*.test.ts'],
  },
})
