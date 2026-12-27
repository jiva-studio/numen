/**
 * How the unit tests of a package run in a document.
 *
 * A worker runs many test files and loads jsdom once. Each file gets its own window and its own
 * copy of every module, so one file cannot affect another.
 */
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

/** The import of every Lucide icon in the build of this package, which holds a file for each icon. */
const BUILT_ICONS = /^\.{1,2}\/.*\/vendor\/@lucide\/vue\/dist\/esm\/lucide-vue\.js$/

export const UNIT_TESTS = {
  environment: 'jsdom',
  pool: 'vmForks' as const,
  // A worker keeps the modules of the files it ran, so it is replaced above this size.
  vmMemoryLimit: '1GB',
  setupFiles: [fileURLToPath(new URL('./vitestSetup.ts', import.meta.url))],
  // Node loads the same icons from one file.
  alias: [
    { find: BUILT_ICONS, replacement: createRequire(import.meta.url).resolve('@lucide/vue') },
  ],
}
