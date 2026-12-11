import js from '@eslint/js'
import globals from 'globals'
import pluginVue from 'eslint-plugin-vue'
import tseslint from 'typescript-eslint'
import prettier from 'eslint-config-prettier'
import numenRules from './numen-rules/index.mjs'
import {
  createClockSelectors,
  createDeterminismSelectors,
  createGlobalRules,
  createPortConfig,
  createPureSegmentConfig,
  createStrictRules,
  createStrictScriptRules,
  createTimerSelectors,
  lifetimes,
  pageGlobals,
  templateRefProperties,
} from './eslint-policies.mjs'

const numenPlugin = numenRules

export {
  createClockSelectors,
  createDeterminismSelectors,
  createGlobalRules,
  createPortConfig,
  createPureSegmentConfig,
  createStrictRules,
  createStrictScriptRules,
  createTimerSelectors,
  lifetimes,
  numenPlugin,
  pageGlobals,
}

/** The rule is shared with configurations that do not build on createBaseConfig. */
export const maxComposableReturnProperties = numenPlugin.rules['max-composable-return-properties']

/**
 * Returns the unified base ESLint flat configuration array for Vue 3 + TypeScript projects.
 *
 * @param {string} dirname The import.meta.dirname of the package
 * @param {object} options Optional overrides; `clockFunction` and `monotonicFunction` name the one function allowed to read each clock, `measureFunction` the one allowed to measure an element; `defaultProject` replaces the files linted outside tsconfig.json
 * @returns {Array}
 */
export function createBaseConfig(dirname, options = {}) {
  const allowDefault = options.defaultProject ?? [
    'eslint.config.js',
    'vitest.config.ts',
    '.storybook/*.ts',
    ...(options.allowDefaultProject || []),
  ]

  const useProjectService = options.useProjectService !== false

  return [
    {
      ignores: [
        'dist/**',
        'storybook-static/**',
        'coverage/**',
        'node_modules/**',
        ...(options.extraIgnores || []),
      ],
    },

    js.configs.recommended,
    ...tseslint.configs.recommended,
    ...pluginVue.configs['flat/essential'],

    {
      plugins: {
        numen: numenPlugin,
      },
      languageOptions: {
        globals: globals.browser,
        parserOptions: {
          ...(useProjectService
            ? {
                projectService: {
                  allowDefaultProject: allowDefault,
                },
                tsconfigRootDir: dirname,
              }
            : {}),
          extraFileExtensions: ['.vue'],
        },
      },
      rules: {
        'no-console': 'error',
        ...createStrictRules({ isTyped: useProjectService }),
        '@typescript-eslint/no-unused-vars': [
          'error',
          { argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrorsIgnorePattern: '^_' },
        ],
        'vue/multi-word-component-names': 'off',
        'max-depth': ['error', 3],
        complexity: ['error', 10],
        'max-lines': ['error', { max: 350, skipBlankLines: true, skipComments: true }],
        'max-params': ['error', 4],
        'max-lines-per-function': [
          'error',
          { max: 80, skipBlankLines: true, skipComments: true, IIFEs: true },
        ],
        'max-statements': ['error', 50],
        'numen/max-composable-return-properties': ['error', { max: 8 }],
        'numen/enforce-vue-reactivity-in-composable': 'error',
        'numen/no-double-type-assertion': 'error',
        'numen/no-comment-only-catch': 'error',
        '@typescript-eslint/no-explicit-any': 'error',
        '@typescript-eslint/consistent-type-assertions': [
          'error',
          {
            assertionStyle: 'as',
            objectLiteralTypeAssertions: 'never',
          },
        ],
      },
    },

    {
      files: ['**/*.vue'],
      languageOptions: {
        parserOptions: {
          parser: tseslint.parser,
          ...(useProjectService
            ? {
                projectService: true,
                tsconfigRootDir: dirname,
              }
            : {}),
          extraFileExtensions: ['.vue'],
        },
      },
      rules: {
        'numen/max-inline-props': ['error', { max: 6 }],
        'numen/vue-script-sections': 'error',
        'numen/max-script-lines': ['error', { max: 100 }],
        'numen/thin-computed': ['error', { maxStatements: 3 }],
        'numen/boolean-prop-naming': 'error',
        'numen/handler-naming': 'error',
        'numen/no-literal-text': 'error',
        'vue/max-lines-per-block': [
          'error',
          {
            template: 140,
            skipBlankLines: true,
          },
        ],
        'vue/define-props-declaration': ['error', 'type-based'],
        'vue/define-emits-declaration': ['error', 'type-based'],
        'vue/require-explicit-emits': 'error',
        'vue/no-undef-components': 'error',
        'vue/attribute-hyphenation': ['error', 'always'],
        'vue/custom-event-name-casing': ['error', 'kebab-case', { ignores: ['update:modelValue'] }],
        'vue/v-on-event-hyphenation': ['error', 'always'],
        'vue/no-unused-refs': 'error',
        'vue/component-api-style': ['error', ['script-setup', 'composition']],
        'vue/component-name-in-template-casing': ['error', 'PascalCase'],
        'vue/padding-line-between-blocks': ['error', 'always'],
        'vue/max-template-depth': ['error', { maxDepth: 4 }],
        'vue/block-order': ['error', { order: ['script', 'template', 'style'] }],
        'vue/define-macros-order': [
          'error',
          {
            order: ['defineOptions', 'defineProps', 'defineModel', 'defineEmits', 'defineSlots'],
          },
        ],
        'vue/no-side-effects-in-computed-properties': 'error',
        'vue/no-async-in-computed-properties': 'error',
        'vue/no-watch-after-await': 'error',
        'vue/no-lifecycle-after-await': 'error',
        'vue/no-ref-as-operand': 'error',
        'vue/no-useless-v-bind': 'error',
        'vue/no-lone-template': 'error',
        'vue/no-useless-mustaches': 'error',
        'vue/prefer-true-attribute-shorthand': 'error',
        'vue/prefer-use-template-ref': 'error',
        'no-restricted-properties': ['error', ...templateRefProperties],
      },
    },

    {
      files: ['**/*.{ts,vue}'],
      ignores: [
        '**/*.test.ts',
        '**/*.stories.ts',
        '.storybook/**',
        '**/testing/**',
        ...(options.portIgnores || []),
      ],
      rules: {
        ...createGlobalRules(),
        'no-restricted-syntax': ['error', ...createDeterminismSelectors(options)],
      },
    },

    createPureSegmentConfig(options),

    {
      files: ['**/lib/**/*.ts'],
      ignores: ['**/*.test.ts', '**/*.stories.ts'],
      rules: {
        'no-restricted-imports': [
          'error',
          {
            paths: [
              {
                name: 'vue',
                message: 'lib/ is pure TypeScript and must not depend on Vue reactivity',
              },
              { name: 'pinia', message: 'lib/ is pure TypeScript and must not depend on Pinia' },
            ],
            patterns: [
              {
                group: ['@vue/*'],
                message: 'lib/ is pure TypeScript and must not depend on @vue/*',
              },
              {
                group: [
                  '../ui/*',
                  '../ui/**',
                  './ui/*',
                  '../model/*',
                  '../model/**',
                  './model/*',
                  '../api/*',
                  '../api/**',
                  './api/*',
                ],
                message: 'lib/ is the lowest segment and cannot import from api/, model/, or ui/',
              },
            ],
          },
        ],
        'numen/pure-segment': 'error',
      },
    },

    {
      files: ['**/model/**/*.ts'],
      ignores: ['**/*.test.ts', '**/*.stories.ts'],
      rules: {
        'no-restricted-imports': [
          'error',
          {
            patterns: [
              {
                group: ['../ui/*', '../ui/**', './ui/*'],
                message: 'model/ must not import upward from ui/',
              },
            ],
          },
        ],
        ...createGlobalRules(
          'take it as a parameter, with `win` of @numen/ui as the browser default',
        ),
      },
    },

    {
      files: ['**/*.vue'],
      ignores: ['**/*.stories.ts', '.storybook/**'],
      rules: {
        'no-restricted-imports': [
          'error',
          {
            patterns: [
              {
                group: [
                  '**/api/wire*',
                  './api/wire*',
                  '../api/wire*',
                  '@connectrpc/*',
                  '@bufbuild/*',
                ],
                message:
                  '.vue components are humble views and must talk to model/composables, never directly to wire/RPC',
              },
            ],
          },
        ],
        ...createGlobalRules(
          'delegate to a composable, or take a template ref',
          templateRefProperties,
        ),
      },
    },

    {
      files: ['**/*.test.ts', '**/*.stories.ts', '.storybook/**'],
      rules: {
        '@typescript-eslint/no-explicit-any': 'off',
        '@typescript-eslint/no-non-null-assertion': 'off',
        '@typescript-eslint/no-unnecessary-condition': 'off',
        '@typescript-eslint/no-unnecessary-type-assertion': 'off',
        '@typescript-eslint/require-await': 'off',
        '@typescript-eslint/unbound-method': 'off',
        'no-console': 'off',
        'no-restricted-globals': 'off',
        'require-yield': 'off',
        'vue/max-template-depth': 'off',
        'vue/max-lines-per-block': 'off',
        'numen/max-script-lines': 'off',
        'numen/thin-computed': 'off',
        'numen/vue-script-sections': 'off',
        'numen/boolean-prop-naming': 'off',
        'numen/handler-naming': 'off',
        'numen/max-composable-return-properties': 'off',
        'numen/enforce-vue-reactivity-in-composable': 'off',
        'numen/no-double-type-assertion': 'off',
        'numen/no-comment-only-catch': 'off',
        '@typescript-eslint/consistent-type-assertions': 'off',
        'max-depth': 'off',
        complexity: 'off',
        'max-lines': 'off',
        'max-params': 'off',
        'max-lines-per-function': 'off',
        'max-statements': 'off',
      },
    },

    {
      files: ['**/*.spec.ts', '**/testing/**', '**/fixtures/**'],
      rules: {
        'max-lines': 'off',
        'numen/max-composable-return-properties': 'off',
        'max-lines-per-function': 'off',
        'max-statements': 'off',
      },
    },

    {
      files: [
        '**/*.test.ts',
        '**/*.spec.ts',
        '**/*.stories.ts',
        '**/testing/**/*.ts',
        '**/fixtures/**/*.ts',
      ],
      rules: { 'numen/no-style-declaration-read': 'error' },
    },

    {
      files: ['**/*.test.ts'],
      rules: { 'numen/no-mock-of-subject-slice': 'error' },
    },

    prettier,
  ]
}

/**
 * The flat configuration of a TypeScript library without Vue (`libs/core/client`,
 * `libs/plugin/loader`): the strict rules, the size limits of files, functions and factories, the
 * package boundary and the determinism of its sources.
 *
 * @param {string} dirname The import.meta.dirname of the package
 * @returns {Array}
 */
export function createPlainLibraryConfig(dirname) {
  const sources = { files: ['**/*.ts'], ignores: ['**/*.test.ts', '**/*.spec.ts'] }
  return [
    { ignores: ['dist/**', 'coverage/**', 'node_modules/**'] },
    js.configs.recommended,
    ...tseslint.configs.recommended,
    {
      plugins: { numen: numenPlugin },
      languageOptions: {
        globals: globals.browser,
        parserOptions: {
          projectService: { allowDefaultProject: ['eslint.config.js'] },
          tsconfigRootDir: dirname,
        },
      },
      rules: {
        'no-console': 'error',
        ...createStrictRules(),
        'numen/no-double-type-assertion': 'error',
        'numen/no-comment-only-catch': 'error',
        '@typescript-eslint/consistent-type-assertions': [
          'error',
          {
            assertionStyle: 'as',
            objectLiteralTypeAssertions: 'never',
          },
        ],
        '@typescript-eslint/no-unused-vars': [
          'error',
          { argsIgnorePattern: '^_', varsIgnorePattern: '^_', caughtErrorsIgnorePattern: '^_' },
        ],
      },
    },
    {
      ...sources,
      rules: {
        'max-lines': ['error', { max: 350, skipBlankLines: true, skipComments: true }],
        'max-lines-per-function': ['error', { max: 60, skipBlankLines: true, skipComments: true }],
        complexity: ['error', 10],
        'max-depth': ['error', 3],
        'max-params': ['error', 3],
        'numen/max-composable-return-properties': ['error', { max: 8 }],
        'no-nested-ternary': 'error',
        'no-restricted-imports': [
          'error',
          {
            patterns: [
              {
                group: ['**/libs/**', '**/apps/**'],
                message:
                  'reach libraries and other applications by their package names (@numen/*), never by relative paths out of the module',
              },
            ],
          },
        ],
        'no-restricted-syntax': [
          'error',
          ...createClockSelectors(),
          {
            selector: 'MemberExpression[object.name="Math"][property.name="random"]',
            message: 'the same input gives the same numbers on any machine on any day',
          },
        ],
      },
    },
    {
      files: ['**/testing/**', '**/fixtures/**'],
      rules: { 'numen/max-composable-return-properties': 'off' },
    },
    {
      files: ['**/*.test.ts', '**/*.spec.ts'],
      rules: {
        'numen/no-mock-of-subject-slice': 'error',
        '@typescript-eslint/no-explicit-any': 'off',
        '@typescript-eslint/no-non-null-assertion': 'off',
        '@typescript-eslint/no-unnecessary-condition': 'off',
        '@typescript-eslint/no-unnecessary-type-assertion': 'off',
        '@typescript-eslint/require-await': 'off',
        '@typescript-eslint/unbound-method': 'off',
        'no-console': 'off',
      },
    },
    {
      files: [
        '**/*.test.ts',
        '**/*.spec.ts',
        '**/*.stories.ts',
        '**/testing/**/*.ts',
        '**/fixtures/**/*.ts',
      ],
      rules: { 'numen/no-style-declaration-read': 'error' },
    },
    prettier,
  ]
}

/**
 * The recommended rules of `eslint-plugin-storybook` for story files, with `csf-component` off: the link from a
 * story to its component is the import graph (`public-component-has-story`), and a screen story has no single
 * component.
 *
 * @param {{ configs: Record<string, Array> }} storybook The `eslint-plugin-storybook` module, imported by the package that declares it
 * @returns {Array}
 */
export function createStoryConfig(storybook) {
  return [
    ...storybook.configs['flat/recommended'],
    { files: ['**/*.stories.ts'], rules: { 'storybook/csf-component': 'off' } },
  ]
}
