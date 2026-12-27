import { playwright } from '@vitest/browser-playwright'
import { defineConfig } from 'vitest/config'
import { UNIT_TESTS } from '@numen/plugin-sdk/vitest'

const BROWSER_TESTS = 'src/**/*.browser.test.ts'

export default defineConfig({
  test: {
    projects: [
      {
        test: {
          ...UNIT_TESTS,
          name: 'unit',
          include: ['src/**/*.test.ts'],
          exclude: [BROWSER_TESTS],
        },
      },
      {
        test: {
          name: 'browser',
          include: [BROWSER_TESTS],
          testTimeout: 30_000,
          browser: {
            enabled: true,
            headless: true,
            provider: playwright(),
            instances: [{ browser: 'chromium' }],
          },
        },
      },
    ],
  },
})
