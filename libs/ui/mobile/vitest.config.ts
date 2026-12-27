import { coverageConfigDefaults, defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { UNIT_TESTS } from '@numen/ui/vitest'
import { createLibraryAliases, createLibraryStoryProject } from '../components/.storybook/library'

export default defineConfig({
  test: {
    coverage: {
      include: ['src/**'],
      exclude: [...coverageConfigDefaults.exclude, '**/*.stories.ts', 'src/**/fixtures/**'],
      reporter: ['text-summary'],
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
