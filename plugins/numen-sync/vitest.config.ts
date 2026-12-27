import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { UNIT_TESTS } from '@numen/plugin-sdk/vitest'

export default defineConfig({
  plugins: [vue()],
  define: { __NUMEN_SHARING__: 'true' },
  test: {
    ...UNIT_TESTS,
  },
})
