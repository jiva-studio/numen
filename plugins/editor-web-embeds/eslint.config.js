import js from '@eslint/js'
import tseslint from 'typescript-eslint'
import pluginVue from 'eslint-plugin-vue'
import prettier from 'eslint-config-prettier'
import boundaries from 'eslint-plugin-boundaries'
import numen from './numen-rules/index.mjs'

const contract = ['plugin-sdk', 'ui']

// The shape of a frontend: `index.ts`, `words.ts` and `types.ts` at its root; slices, each a folder
// `<slice>/` of `index.ts` and the segments `ui`, `model`, `api`, `lib`; and, at the root, the parts the
// slices share and the entry composes: `api` and `lib` are reached by the slices, `ui` and `model` compose
// them. A slice is reached only through its `index.ts` and reaches no sibling slice.
const sameSlice = { slice: '{{ from.element.captured.slice }}' }
const sharedFiles = { file: { categories: 'root-shared' } }
const sharedParts = { element: { type: ['api', 'lib'] } }
const otherSlice = { element: { type: 'slice' }, file: { categories: 'public' } }
const selectOwnSlice = (types) => ({ element: { type: types, captured: sameSlice } })
const slicePolicies = [
  { allow: { to: { module: { origin: ['external', 'core'] } } } },
  { from: { file: { categories: 'root-shared' } }, allow: { to: sharedFiles } },
  {
    from: { file: { categories: 'root-index' } },
    allow: {
      to: [sharedFiles, sharedParts, otherSlice, { element: { type: ['ui', 'model'] } }],
    },
  },
  {
    from: { element: { type: 'ui' } },
    allow: {
      to: [sharedFiles, sharedParts, otherSlice, { element: { type: ['ui', 'model'] } }],
    },
  },
  {
    from: { element: { type: 'model' } },
    allow: { to: [sharedFiles, sharedParts, otherSlice, { element: { type: 'model' } }] },
  },
  {
    from: { element: { type: 'api' } },
    allow: { to: [sharedFiles, sharedParts] },
  },
  {
    from: { element: { type: 'lib' } },
    allow: { to: [sharedFiles, { element: { type: 'lib' } }] },
  },
  {
    from: { element: { type: 'slice-ui' } },
    allow: {
      to: [
        sharedFiles,
        sharedParts,
        selectOwnSlice(['slice-ui', 'slice-model', 'slice-api', 'slice-lib']),
      ],
    },
  },
  {
    from: { element: { type: 'slice-model' } },
    allow: {
      to: [sharedFiles, sharedParts, selectOwnSlice(['slice-model', 'slice-api', 'slice-lib'])],
    },
  },
  {
    from: { element: { type: 'slice-api' } },
    allow: { to: [sharedFiles, sharedParts, selectOwnSlice(['slice-api', 'slice-lib'])] },
  },
  {
    from: { element: { type: 'slice-lib' } },
    allow: { to: [sharedFiles, { element: { type: 'lib' } }, selectOwnSlice(['slice-lib'])] },
  },
  {
    from: { element: { type: 'slice' } },
    allow: {
      to: [
        sharedFiles,
        sharedParts,
        selectOwnSlice(['slice-ui', 'slice-model', 'slice-api', 'slice-lib', 'slice']),
      ],
    },
  },
]

// A later `no-restricted-imports` replaces the option instead of merging it, so every override spreads these.
const basePatterns = [
  {
    group: ['@/**', '@/pages/**', '@/shared/**', '@/entities/**', '@/features/**', '@/app/**'],
    message:
      'plugins must not import host internals (@/*); use @numen/plugin-sdk or @numen/ui instead',
  },
  {
    group: ['@plugins', '@plugins/**'],
    message: 'a plugin names no other plugin; share through @numen/plugin-sdk',
  },
  {
    group: ['@numen/*', ...contract.flatMap((name) => [`!@numen/${name}`, `!@numen/${name}/**`])],
    message: 'a plugin names only @numen/plugin-sdk, @numen/ui and its own directory',
  },
]

const lifetimes = [
  { name: 'requestAnimationFrame', port: 'the schedule a Clock carries' },
  { name: 'cancelAnimationFrame', port: 'the cancel a Clock carries' },
  { name: 'matchMedia', port: 'a prop, or CSS where the browser already knows' },
]

const pageGlobals = ['window', 'document', 'navigator', 'location']

const templateRefProperties = ['querySelector', 'querySelectorAll', 'getElementById'].map(
  (property) => ({
    object: 'document',
    property,
    message: 'a component finding its own children takes a template ref',
  }),
)

function createGlobalRules(pagePort, properties = []) {
  const lifetimeGlobals = lifetimes.map(({ name, port }) => ({
    name,
    message: `${name} has a lifetime a test must hold still — take ${port}`,
  }))
  if (!pagePort) return { 'no-restricted-globals': ['error', ...lifetimeGlobals] }
  const formatPageMessage = (name) => `${name} belongs to the browser page — ${pagePort}`
  return {
    'no-restricted-globals': [
      'error',
      ...lifetimeGlobals,
      ...pageGlobals.map((name) => ({ name, message: formatPageMessage(name) })),
    ],
    'no-restricted-properties': [
      'error',
      ...properties,
      ...pageGlobals.map((property) => ({
        object: 'globalThis',
        property,
        message: formatPageMessage(property),
      })),
    ],
  }
}

export default [
  {
    ignores: ['dist/**', 'coverage/**', 'node_modules/**', 'stories/.storybook/**'],
  },
  js.configs.recommended,
  ...tseslint.configs.recommended,
  ...pluginVue.configs['flat/recommended'],
  {
    files: ['**/*.{ts,vue}'],
    languageOptions: {
      parserOptions: {
        parser: tseslint.parser,
        projectService: { allowDefaultProject: ['vite.config.ts', 'vitest.config.ts'] },
        tsconfigRootDir: import.meta.dirname,
        extraFileExtensions: ['.vue'],
      },
    },
    rules: {
      // The strict set: every promise is awaited, returned or given an error channel; no
      // statement discards a value with `void`; no block or function body is empty.
      'no-void': 'error',
      'no-empty': ['error', { allowEmptyCatch: false }],
      'no-empty-function': 'off',
      '@typescript-eslint/no-empty-function': 'error',
      '@typescript-eslint/no-floating-promises': ['error', { ignoreVoid: false }],
      '@typescript-eslint/no-misused-promises': 'error',
      '@typescript-eslint/await-thenable': 'error',
      '@typescript-eslint/switch-exhaustiveness-check': [
        'error',
        { considerDefaultExhaustiveForUnions: true },
      ],
      complexity: ['error', 10],
      'max-lines': ['error', { max: 350, skipBlankLines: true, skipComments: true }],
      'max-depth': ['error', 3],
      'max-params': ['error', 4],
      'max-lines-per-function': [
        'error',
        { max: 80, skipBlankLines: true, skipComments: true, IIFEs: true },
      ],
      'max-statements': ['error', 50],
      'no-nested-ternary': 'error',
      'no-console': 'error',
      'no-undef': 'off',
      'vue/multi-word-component-names': 'off',
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/no-unused-vars': [
        'error',
        { argsIgnorePattern: '^_', varsIgnorePattern: '^_' },
      ],
      'no-restricted-imports': ['error', { patterns: basePatterns }],
    },
  },
  {
    files: ['**/*.{ts,vue}'],
    ignores: ['**/*.test.ts', '**/*.stories.ts', 'stories/.storybook/**', '**/testing/**'],
    rules: {
      ...createGlobalRules(),
      'no-restricted-syntax': [
        'error',
        {
          selector: 'MemberExpression[object.name="Date"][property.name="now"]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector:
            'MemberExpression[object.type="MemberExpression"][object.object.name="globalThis"][object.property.name="Date"][property.name="now"]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector: 'NewExpression[callee.name="Date"][arguments.length=0]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector:
            'NewExpression[callee.type="MemberExpression"][callee.object.name="globalThis"][callee.property.name="Date"][arguments.length=0]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector: 'CallExpression[callee.name="Date"]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector:
            'CallExpression[callee.type="MemberExpression"][callee.object.name="globalThis"][callee.property.name="Date"]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector: 'MemberExpression[object.name="performance"][property.name="now"]',
          message: 'the clock is a port — take the now a Clock carries',
        },
        {
          selector: 'MemberExpression[object.name="Math"][property.name="random"]',
          message: 'the same input gives the same numbers on any machine on any day',
        },
        {
          selector: 'MemberExpression[property.name="getBoundingClientRect"]',
          message: 'what the window measures is a port — take it as a value',
        },
        {
          selector: 'MemberExpression[property.name="matchMedia"]',
          message: 'a reader who asks for less motion is answered in CSS',
        },
      ],
    },
  },
  {
    files: ['frontend/**/*.{ts,vue}'],
    ignores: ['**/*.test.ts', '**/*.stories.ts', 'frontend/**/{fixtures,testdata,testing}/**'],
    plugins: { boundaries },
    settings: {
      'import/resolver': { typescript: { alwaysTryTypes: true } },
      'boundaries/elements': [
        { type: 'ui', pattern: 'frontend/ui' },
        { type: 'model', pattern: 'frontend/model' },
        { type: 'api', pattern: 'frontend/api' },
        { type: 'lib', pattern: 'frontend/lib' },
        { type: 'slice-ui', pattern: 'frontend/*/ui', capture: ['slice'] },
        { type: 'slice-model', pattern: 'frontend/*/model', capture: ['slice'] },
        { type: 'slice-api', pattern: 'frontend/*/api', capture: ['slice'] },
        { type: 'slice-lib', pattern: 'frontend/*/lib', capture: ['slice'] },
        { type: 'slice', pattern: 'frontend/*', capture: ['slice'] },
      ],
      'boundaries/files': [
        { category: 'root-index', pattern: 'frontend/index.ts' },
        { category: 'root-shared', pattern: 'frontend/{words,types}.ts' },
        { category: 'public', pattern: 'frontend/*/index.ts' },
      ],
    },
    rules: {
      'boundaries/no-unknown-files': 'error',
      'boundaries/dependencies': ['error', { default: 'disallow', policies: slicePolicies }],
    },
  },
  {
    files: ['**/lib/**/*.ts'],
    ignores: ['**/*.test.ts', '**/*.stories.ts'],
    plugins: { numen },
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
            ...basePatterns,
            { group: ['@vue/*'], message: 'lib/ is pure TypeScript and must not depend on @vue/*' },
            {
              group: ['ui', 'model', 'api'].flatMap((segment) => [
                `./**/${segment}`,
                `./**/${segment}/**`,
                `../**/${segment}`,
                `../**/${segment}/**`,
              ]),
              message: 'lib/ is the lowest segment and cannot import from api/, model/, or ui/',
            },
            {
              group: ['**/*.vue'],
              message: 'lib/ is pure TypeScript and imports no component',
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
            ...basePatterns,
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
    ignores: ['**/*.stories.ts', 'stories/.storybook/**'],
    rules: {
      'no-restricted-imports': [
        'error',
        {
          patterns: [
            ...basePatterns,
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
    files: ['**/*.{ts,vue}'],
    ignores: ['**/*.test.ts', '**/*.stories.ts', 'stories/.storybook/**', '**/testing/**'],
    plugins: { numen },
    rules: {
      'numen/max-composable-return-properties': ['error', { max: 8 }],
      'numen/enforce-vue-reactivity-in-composable': 'error',
      'numen/no-double-type-assertion': 'error',
      'numen/no-comment-only-catch': 'error',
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
    plugins: { numen },
    rules: {
      'numen/max-inline-props': ['error', { max: 6 }],
      'numen/vue-script-sections': 'error',
      'numen/handler-naming': 'error',
      'numen/max-script-lines': ['error', { max: 100 }],
      'numen/thin-computed': ['error', { maxStatements: 3 }],
      'numen/boolean-prop-naming': 'error',
      'numen/no-literal-text': 'error',
      'vue/max-lines-per-block': [
        'error',
        {
          template: 140,
          skipBlankLines: true,
        },
      ],
      'vue/max-template-depth': ['error', { maxDepth: 4 }],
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
    plugins: { numen },
    rules: {
      'numen/no-style-declaration-read': 'error',
    },
  },
  {
    files: ['**/*.test.ts'],
    plugins: { numen },
    rules: {
      'numen/no-mock-of-subject-slice': 'error',
    },
  },
  {
    files: ['**/*.test.ts', '**/*.stories.ts', 'stories/.storybook/**'],
    rules: {
      '@typescript-eslint/no-explicit-any': 'off',
      'no-console': 'off',
      'no-restricted-globals': 'off',
      'require-yield': 'off',
      'max-lines': 'off',
      'max-depth': 'off',
      complexity: 'off',
      'max-params': 'off',
      'max-lines-per-function': 'off',
      'max-statements': 'off',
    },
  },
  {
    files: ['**/testing/**', '**/fixtures/**'],
    rules: {
      'max-lines-per-function': 'off',
      'max-statements': 'off',
    },
  },
  // Configuration scripts are outside the TypeScript project.
  {
    files: ['**/*.js'],
    ...tseslint.configs.disableTypeChecked,
  },
  prettier,
]
