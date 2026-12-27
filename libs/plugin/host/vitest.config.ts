import { defineConfig } from 'vitest/config'
import { UNIT_TESTS } from '@numen/plugin-sdk/vitest'
import { getPointerBrowser } from '../../ui/components/.storybook/browser'

export default defineConfig({
  test: {
    projects: [
      {
        test: {
          name: 'unit',
          ...UNIT_TESTS,
          include: ['src/**/*.test.ts'],
          exclude: ['src/**/*.browser.test.ts'],
        },
      },
      {
        test: {
          name: 'browser',
          include: ['src/**/*.browser.test.ts'],
          testTimeout: 30_000,
          browser: getPointerBrowser(),
        },
      },
    ],
  },
})
