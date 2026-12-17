/** The application as a person gets it: the installer built from this commit, installed and started in the system. */
import { execFileSync, spawn, spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { expect } from '@playwright/test'

const INSTALLERS: Readonly<Partial<Record<string, RegExp>>> = {
  darwin: /^Numen-.+\.dmg$/u,
  win32: /^Numen-.+\.exe$/u,
}
const WINDOWS_PROGRAM = 'C:\\Program Files\\Numen\\numen-notes.exe'
const WINDOW_OWNER_SOURCE = fileURLToPath(new URL('../support/window-owner.swift', import.meta.url))
const WINDOW_LIMIT_MS = 60_000
const POLL_MS = 2_000

/** The installer for the platform in the folder the run downloaded its release builds to. */
export const findInstaller = (folder: string | undefined, platform: string): string | undefined => {
  const pattern = INSTALLERS[platform]
  if (!folder || pattern === undefined || !fs.existsSync(folder)) return undefined
  const name = fs.readdirSync(folder).find((one) => pattern.test(one))
  return name === undefined ? undefined : path.join(folder, name)
}

export const getInstaller = (): string | undefined =>
  findInstaller(process.env.NUMEN_INSTALLERS, process.platform)

export class InstalledApp {
  private folder: string | undefined
  private owner: string | undefined
  private isStarted = false

  install(installer: string): void {
    this.folder = fs.mkdtempSync(path.join(os.tmpdir(), 'numen-installed-'))
    if (process.platform === 'darwin') this.installFromDiskImage(installer)
    else execFileSync(installer, ['/S'])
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
