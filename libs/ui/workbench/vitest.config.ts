import { coverageConfigDefaults, defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { UNIT_TESTS } from '@numen/ui/vitest'
import { createLibraryAliases, createLibraryStoryProject } from '../components/.storybook/library'

export default defineConfig({
  test: {
    // The floor the unit tests stand on. Each number is where the suite is
    // today, so a change may only raise it.
    coverage: {
      include: ['src/**'],
      exclude: [...coverageConfigDefaults.exclude, '**/*.stories.ts', 'src/**/fixtures/**', 'src/vite.ts'],
      reporter: ['text-summary'],
      thresholds: { statements: 95, branches: 91, functions: 94, lines: 95 },
    },
    projects: [
      {
        plugins: [vue()],
        resolve: { alias: createLibraryAliases(import.meta.url) },
        test: {
          name: 'unit',
          ...UNIT_TESTS,
          include: ['src/**/*.test.ts'],
          testTimeout: 30_000,
        },
      },
      createLibraryStoryProject(import.meta.url),
    ],
  },
})
