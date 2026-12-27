// Correctness and strictness for the Numen Pro Remotion promo project.

import js from '@eslint/js'
import globals from 'globals'
import tseslint from 'typescript-eslint'
import { createStrictRules, createStrictScriptRules } from '../../lint-layers/base-eslint.mjs'

export default [
  { ignores: ['node_modules/**', 'out/**'] },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  {
    // The page functions of shoot.mjs run in the browser.
    files: ['**/*.mjs'],
    languageOptions: {
      globals: { ...globals.node, ...globals.browser },
      parserOptions: { tsconfigRootDir: import.meta.dirname },
    },
    rules: { ...createStrictScriptRules() },
  },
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
