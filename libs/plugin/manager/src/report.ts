/** What the public registry publishes about a plugin besides its security, as the plugin page reads it. */

/** The result of one check the registry runs; `info` states a fact and `skipped` was not run. */
export type PluginCheckStatus = 'pass' | 'warn' | 'fail' | 'info' | 'skipped'

/** One check the registry ran on a plugin and what it found, in lines of text. */
export interface PluginCheck {
  readonly id: string
  readonly status: PluginCheckStatus
  readonly detail: string
}

/**
 * One version of a plugin: `date` is the ISO 8601 time of its release, `changes` are its changes one
 * per line, and `notes` are its notes in Markdown where the author wrote notes instead.
 */
export interface PluginRelease {
  readonly version: string
  readonly date: string
  readonly changes: readonly string[]
  readonly notes: string
}

/** The language a quality measure is of; `all` measures the plugin as a whole. */
export type PluginQualityKind = 'go' | 'ts' | 'all'

/** The mutation score and the coverage of one language of a plugin, in percent; null where not taken. */
export interface PluginQualityTarget {
  readonly kind: PluginQualityKind
  readonly mutationScore: number | null
  readonly coverage: number | null
}

/** What the tests of a plugin measure and how many there are; the author may report them. */
export interface PluginQuality {
  readonly isReportedByAuthor: boolean
  readonly targets: readonly PluginQualityTarget[]
  readonly goTests: number
  readonly typescriptTests: number
  readonly stories: number
}

/** One direct third-party package; `ecosystem` is go or npm and `license` is empty where unknown. */
export interface PluginDependency {
  readonly ecosystem: string
  readonly name: string
  readonly version: string
  readonly license: string
}

/** One known vulnerability of a third-party package and the address of its advisory. */
export interface PluginVulnerability {
  readonly id: string
  readonly url: string
  readonly summary: string
  readonly ecosystem: string
  readonly name: string
  readonly version: string
}

/** The third-party code of a plugin: its direct packages, the counts of indirect ones, their vulnerabilities. */
export interface PluginDependencies {
  readonly packages: readonly PluginDependency[]
  readonly indirectGo: number
  readonly indirectNpm: number
  readonly vulnerabilities: readonly PluginVulnerability[]
}

/** The file of a download for one platform, such as `linux/amd64`; `size` is in bytes, null where unknown. */
export interface PluginDownloadFile {
  readonly platform: string
  readonly size: number | null
  readonly sha256: string
}

/** A file a plugin downloads when it runs, such as a runtime, with its file of each platform. */
export interface PluginDownload {
  readonly id: string
  readonly kind: string
  readonly version: string
  readonly platforms: readonly PluginDownloadFile[]
}

/** One file of the release of a plugin; `arch` and `sha256` are empty where the registry names none. */
export interface PluginArtifact {
  readonly name: string
  readonly platform: string
  readonly arch: string
  readonly size: number
  readonly sha256: string
  readonly url: string
}

/**
 * The report of a plugin: its releases of every version, newest first, and, of the version the
 * registry lists, its checks, quality, dependencies, downloads and release files. `quality` and
 * `dependencies` are null where the registry measured or read none.
 */
export interface PluginReport {
  readonly releases: readonly PluginRelease[]
  readonly checks: readonly PluginCheck[]
  readonly quality: PluginQuality | null
  readonly dependencies: PluginDependencies | null
  readonly downloads: readonly PluginDownload[]
  readonly artifacts: readonly PluginArtifact[]
}
