/** The application as a person gets it: the package of the latest nightly release, installed and started in the system. */
import { execFileSync, spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { Readable } from 'node:stream'
import { pipeline } from 'node:stream/promises'
import { fileURLToPath } from 'node:url'
import { expect } from '@playwright/test'

const RELEASES = 'https://api.github.com/repos/jiva-studio/numen/releases?per_page=50'
const PACKAGES: Readonly<Partial<Record<string, string>>> = {
  darwin: 'numen-macos.dmg',
  win32: 'numen-windows-setup.exe',
}
const WINDOWS_PROGRAM = 'C:\\Program Files\\Numen\\numen-notes.exe'
const WINDOW_OWNER_SOURCE = fileURLToPath(new URL('../support/window-owner.swift', import.meta.url))
const WINDOW_LIMIT_MS = 60_000
const POLL_MS = 2_000

export type Release = {
  readonly tag_name: string
  readonly prerelease: boolean
  readonly assets: readonly { readonly name: string; readonly browser_download_url: string }[]
}

export const isInstallable = (): boolean => process.platform in PACKAGES

/** The releases come newest first. */
export const pickNightly = (releases: readonly Release[]): Release | undefined =>
  releases.find((one) => one.prerelease && one.tag_name.includes('-nightly.'))

const fetchOk = async (address: string): Promise<Response> => {
  const token = process.env.GITHUB_TOKEN
  const response = await fetch(address, {
    headers: {
      'User-Agent': 'numen-acceptance',
      ...(token && { Authorization: `Bearer ${token}` }),
    },
  })
  if (!response.ok) throw new Error(`${address} answered ${response.status}`)
  return response
}

export class InstalledApp {
  private folder: string | undefined
  private owner: string | undefined
  private isStarted = false

  async install(): Promise<void> {
    const name = PACKAGES[process.platform]
    if (name === undefined) throw new Error(`no package is installed on ${process.platform}`)
    const release = pickNightly((await (await fetchOk(RELEASES)).json()) as Release[])
    const asset = release?.assets.find((one) => one.name === name)
    if (asset === undefined) throw new Error(`the latest nightly release has no file ${name}`)
    this.folder = fs.mkdtempSync(path.join(os.tmpdir(), 'numen-installed-'))
    const file = path.join(this.folder, name)
    const response = await fetchOk(asset.browser_download_url)
    await pipeline(Readable.fromWeb(response.body as never), fs.createWriteStream(file))
    if (process.platform === 'darwin') this.installFromDiskImage(file)
    else execFileSync(file, ['/S'])
  }

  private installFromDiskImage(file: string): void {
    const mount = path.join(this.folder as string, 'disk')
    fs.mkdirSync(mount)
    execFileSync('hdiutil', ['attach', '-nobrowse', '-readonly', '-mountpoint', mount, file])
    try {
      execFileSync('ditto', [path.join(mount, 'Numen Notes.app'), this.getMacApp()])
    } finally {
      execFileSync('hdiutil', ['detach', mount, '-quiet'])
    }
  }

  private getMacApp(): string {
    return path.join(this.folder as string, 'Numen Notes.app')
  }

  start(): void {
    this.isStarted = true
    if (process.platform === 'darwin') {
      execFileSync('open', [this.getMacApp()])
      return
    }
    spawn(WINDOWS_PROGRAM, [], { detached: true, stdio: 'ignore' }).unref()
  }

  async expectWindow(): Promise<void> {
    await expect
      .poll(() => this.isWindowShown(), {
        intervals: [POLL_MS],
        timeout: WINDOW_LIMIT_MS,
        message: `the application showed no window in ${WINDOW_LIMIT_MS / 1000} seconds`,
      })
      .toBe(true)
  }

  private isWindowShown(): boolean {
    try {
      if (process.platform === 'darwin') {
        this.owner ??= this.buildWindowOwner()
        execFileSync(this.owner, ['Numen Notes'], { stdio: 'ignore' })
        return true
      }
      const title = execFileSync(
        'powershell',
        [
          '-NoProfile',
          '-Command',
          '(Get-Process numen-notes -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 }).MainWindowTitle',
        ],
        { encoding: 'utf8' },
      )
      return title.trim() !== ''
    } catch {
      return false
    }
  }

  private buildWindowOwner(): string {
    const program = path.join(this.folder as string, 'window-owner')
    execFileSync('swiftc', ['-O', WINDOW_OWNER_SOURCE, '-o', program])
    return program
  }

  private kill(): void {
    if (process.platform === 'win32')
      spawnSync('taskkill', ['/IM', 'numen-notes.exe', '/F'], { stdio: 'ignore' })
    else if (process.platform === 'darwin')
      spawnSync('pkill', ['-x', 'numen-notes'], { stdio: 'ignore' })
  }

  stop(): void {
    if (this.isStarted) this.kill()
    if (this.folder !== undefined) fs.rmSync(this.folder, { recursive: true, force: true })
  }
}
