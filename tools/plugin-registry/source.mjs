/**
 * What the registry reads from the source folder of a plugin, the same for a plugin of this
 * repository and a clone of another: its third-party dependencies with their licenses, their known
 * vulnerabilities, its network use and the Vue components no story shows.
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import {
  createGoLicenseReader,
  getModuleKey,
  isLockedNpmPackage,
  listNpmDependencies,
  listNpmPackages,
  parseGoMod,
} from './dependencies.mjs'
import { readNetworkUse } from './network.mjs'
import { listUnstoriedComponents } from './tests.mjs'
import { createLockfileScanner, scanPluginVulnerabilities } from './vulnerabilities.mjs'

/** The npm lockfile of a repository root. */
export const LOCKFILE = 'package-lock.json'

const readJson = (file) => (existsSync(file) ? JSON.parse(readFileSync(file, 'utf8')) : null)

/**
 * The readers that call outside tools; a test passes its own.
 *
 * @param {{ root: string, isOffline: boolean }} options
 * @returns {{ isOffline: boolean, readGoLicenses: ReturnType<typeof createGoLicenseReader>, scanLockfile: ReturnType<typeof createLockfileScanner> }}
 */
export const createSourceReaders = ({ root, isOffline }) => ({
  isOffline,
  readGoLicenses: createGoLicenseReader({ root, isOffline }),
  scanLockfile: createLockfileScanner(),
})

const OFFLINE_SCAN = { vulnerabilities: null, reason: 'Not run offline.' }

/** The dependencies of the plugin folder `dir` by its go.mod and the lockfile of `lockRoot`. */
const readDependencyScope = (dir, lockRoot) => {
  const goModFile = join(dir, 'go.mod')
  const requires = existsSync(goModFile) ? parseGoMod(readFileSync(goModFile, 'utf8')) : []
  const lockfile = join(lockRoot, LOCKFILE)
  const lock = readJson(lockfile)
  const npm = listNpmDependencies(readJson(join(dir, 'package.json')), lock)
  return {
    goModFile,
    requires,
    lockfile,
    lock,
    npm,
    npmPackages: listNpmPackages(lock, npm.map((one) => one.name)),
  }
}

const scanDependencyScope = (readers, scope) =>
  readers.isOffline
    ? OFFLINE_SCAN
    : scanPluginVulnerabilities(readers.scanLockfile, {
        goMod: scope.requires.length > 0 ? scope.goModFile : null,
        lockfile: scope.lock ? scope.lockfile : null,
        npmPackages: scope.npmPackages,
        unlockedNpm: scope.npm
          .map((one) => one.name)
          .filter((name) => !isLockedNpmPackage(scope.lock, name)),
      })

/**
 * The known vulnerabilities of the dependencies of the plugin folder `dir`, whose npm packages
 * the lockfile of `lockRoot` resolves.
 *
 * @param {{ dir: string, lockRoot: string, readers: ReturnType<typeof createSourceReaders> }} options
 * @returns {Promise<{ vulnerabilities: object[] | null, reason: string }>}
 */
export const scanSource = ({ dir, lockRoot, readers }) =>
  scanDependencyScope(readers, readDependencyScope(dir, lockRoot))

/**
 * The source facts of the plugin folder `dir`, whose npm packages the lockfile of `lockRoot`
 * resolves.
 *
 * @param {object} options
 * @param {string} options.dir - the plugin folder
 * @param {string} options.lockRoot - the folder that holds package-lock.json
 * @param {Record<string, any>} options.json - the manifest in the schema's JSON form
 * @param {ReturnType<typeof createSourceReaders>} options.readers
 */
export const inspectSource = async ({ dir, lockRoot, json, readers }) => {
  const scope = readDependencyScope(dir, lockRoot)
  const { requires, npm, npmPackages } = scope
  const direct = requires.filter((one) => !one.isIndirect)
  const licenses = await readers.readGoLicenses(direct)
  const directNames = new Set(npm.map((one) => one.name))
  const dependencies = {
    packages: [
      ...direct.map((one) => ({
        ecosystem: 'go',
        name: one.name,
        version: one.version,
        license: licenses.get(getModuleKey(one)) ?? null,
      })),
      ...npm.map((one) => ({ ecosystem: 'npm', ...one })),
    ],
    indirect: {
      go: requires.length - direct.length,
      npm: npmPackages.filter((one) => !directNames.has(one.name)).length,
    },
  }
  return {
    dependencies,
    scan: await scanDependencyScope(readers, scope),
    network: readNetworkUse(dir, json),
    stories: listUnstoriedComponents(dir),
  }
}
