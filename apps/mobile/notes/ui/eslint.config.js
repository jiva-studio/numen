// Correctness and boundaries for the phone, on the rules `@numen/ui` already
// defines. Nothing here concerns code style: formatting is manual, and a style
// rule would rewrite files.
//
// The library's ban on importing the domain is the one rule that does not apply
// to this package: an application is where the vault concept belongs.

import tseslint from 'typescript-eslint'
import boundaries from 'eslint-plugin-boundaries'
import { createBaseConfig, createPortConfig } from '../../../../tools/lint-layers/base-eslint.mjs'
import {
  createLayerConfig,
  createLayerElements,
  createLayerPolicies,
} from '../../../../tools/lint-layers/layers.mjs'

const layerOrder = ['shared', 'entities', 'features', 'pages', 'app']
const sliceLayers = ['entities', 'features', 'pages']

const layerElements = createLayerElements({
  order: layerOrder,
  sliceLayers,
  extra: [{ type: 'testing', pattern: 'src/testing' }],
})

const layerPolicies = createLayerPolicies({
  order: layerOrder,
  sliceLayers,
  indexOnly: true,
  extra: [
    { allow: { to: { element: { type: 'testing' } } } },
    // Test support reaches a slice through its index, as the code it supports does.
    ...layerOrder.map((type) => ({
      from: { element: { type: 'testing' } },
      allow: {
        to: {
          element: { type },
          ...(sliceLayers.includes(type) ? { file: { categories: 'public' } } : {}),
        },
      },
    })),
  ],
})

export default tseslint.config(
  ...createBaseConfig(import.meta.dirname, {
    // The `*.config.ts` files are in tsconfig.json; only this file and Storybook's are outside it.
    defaultProject: ['eslint.config.js', '.storybook/main.ts', '.storybook/preview.ts'],
  }),

  // FSD layer hierarchy and boundaries enforcement
  createLayerConfig({
    boundaries,
    elements: layerElements,
    policies: layerPolicies,
    categories: [
      { category: 'public', pattern: 'src/*/*/index.ts' },
      { category: 'entry', pattern: 'src/main.ts' },
    ],
  }),

  // Limits on complexity and file length for handwritten sources.
  {
    files: ['src/**/*.{ts,vue}'],
    ignores: ['src/**/*.test.ts'],
    rules: {
      'max-lines': ['error', { max: 250, skipBlankLines: false, skipComments: false }],
      complexity: ['error', 10],
      'max-depth': ['error', 3],
    },
  },

  // The `slot` of an Ionic component places it in a slot of the web component around it, which no Vue slot can do.
  {
    files: ['src/**/*.vue'],
    rules: {
      'vue/no-deprecated-slot-attribute': ['error', { ignore: ['/^Ion[A-Z]/'] }],
    },
  },

  // Anything with a lifetime a test must hold still is a port.
  ...createPortConfig({
    files: ['src/**/*.ts'],
    ignores: ['src/**/*.test.ts', 'src/**/*.stories.ts', 'src/testing/**'],
  }),

  // The device check drives the page from node; scripts/tsconfig.json type-checks it.
  {
    files: ['scripts/**/*.mjs'],
    languageOptions: { globals: { process: 'readonly' } },
  },
)
