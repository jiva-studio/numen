// Correctness and strictness for the Numen Sync Remotion promo project.

import js from '@eslint/js'
import globals from 'globals'
import tseslint from 'typescript-eslint'
import { createStrictRules } from '../../lint-layers/base-eslint.mjs'

export default [
  { ignores: ['node_modules/**', 'out/**'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      globals: globals.browser,
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
    rules: {
      ...createStrictRules(),
    },
  },
]
