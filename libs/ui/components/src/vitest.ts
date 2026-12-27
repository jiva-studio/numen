/**
 * How the unit tests of a package run in a document.
 *
 * A worker runs many test files and loads jsdom once. Each file gets its own window and its own
 * copy of every module, so one file cannot affect another.
 */
import { fileURLToPath } from 'node:url'

export const UNIT_TESTS = {
  environment: 'jsdom',
  pool: 'vmForks' as const,
  // A worker keeps the modules of the files it ran, so it is replaced above this size.
  vmMemoryLimit: '1GB',
  setupFiles: [fileURLToPath(new URL('./vitestSetup.ts', import.meta.url))],
}
