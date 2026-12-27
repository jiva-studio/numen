import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { UNIT_TESTS } from '@numen/plugin-sdk/vitest'

export default defineConfig({
  plugins: [vue()],
  test: {
    ...UNIT_TESTS,
    setupFiles: [...UNIT_TESTS.setupFiles, './frontend/testing/noLayout.ts'],
    testTimeout: 30_000,
  },
})
