import { join } from 'node:path'
import storybook from 'eslint-plugin-storybook'
import tseslint from 'typescript-eslint'
import { createBaseConfig, createStoryConfig } from '../lint-layers/base-eslint.mjs'

export default tseslint.config(
  ...createBaseConfig(import.meta.dirname, {
    extraIgnores: ['eslint.config.js'],
    defaultProject: [],
  }),

  ...createStoryConfig(storybook),

  // `make tools_lint` runs ESLint from `tools/`, and the rule looks for the package file where ESLint runs.
  {
    files: ['.storybook/**/*.ts'],
    rules: {
      'storybook/no-uninstalled-addons': [
        'error',
        { packageJsonLocation: join(import.meta.dirname, 'package.json') },
      ],
    },
  },
)
