import { execFileSync, type ChildProcess } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'

export const EXECUTABLE_SUFFIX = process.platform === 'win32' ? '.exe' : ''

/** Makes the folders a server keeps its state in, and the runtime folder of its home. */
export function createStateFolders(state: string): void {
  for (const name of ['config', 'cache', 'data', 'state', 'home']) fs.mkdirSync(path.join(state, name))
  fs.mkdirSync(path.join(state, 'home', 'run'))
}

/** The places Windows programs look the home, the settings and the data of a user up in. */
export function getWindowsEnvironment(state: string): Record<string, string> {
  if (process.platform !== 'win32') return {}
  return {
    APPDATA: path.join(state, 'config'),
    LOCALAPPDATA: path.join(state, 'data'),
    USERPROFILE: path.join(state, 'home'),
  }
}

/** A plugin of the application is a child of its process; Windows leaves the children alive when only the parent is killed. */
export function stopProcessTree(child: ChildProcess): void {
  if (process.platform !== 'win32' || child.pid === undefined) {
    child.kill('SIGTERM')
    return
  }
  try {
    execFileSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], { stdio: 'ignore' })
  } catch {
    child.kill()
  }
}

export function getSettingsFolder(state: string): string {
  return process.platform === 'darwin'
    ? path.join(state, 'home', 'Library', 'Application Support', 'numen')
    : path.join(state, 'config', 'numen')
}

function getDataFolder(state: string): string {
  return process.platform === 'linux' ? path.join(state, 'data', 'numen') : getSettingsFolder(state)
}

export function getCacheFolder(state: string): string {
  if (process.platform === 'darwin') return path.join(state, 'home', 'Library', 'Caches', 'numen')
  return path.join(state, process.platform === 'win32' ? 'data' : 'cache', 'numen')
}

/** The cache folder the application grants the plugin. */
export function getPluginCacheFolder(state: string, pluginId: string): string {
  return path.join(getCacheFolder(state), 'plugin-storage', 'plugins', pluginId)
}

export function readApplicationLog(state: string): string {
  const serverLog = fs.readFileSync(path.join(state, 'server.log'), 'utf8')
  const folder = path.join(getDataFolder(state), 'logs')
  if (!fs.existsSync(folder)) return serverLog
  const files = fs.readdirSync(folder).filter((name) => name.endsWith('.jsonl')).sort()
  return [serverLog, ...files.map((name) => `--- ${name}\n${fs.readFileSync(path.join(folder, name), 'utf8')}`)].join('\n')
}

/** A command of npm is a .cmd shim on Windows, a program of its own is an .exe. */
export function isCommandOnPath(command: string): boolean {
  const base = path.basename(command, EXECUTABLE_SUFFIX)
  const names = process.platform === 'win32' ? [`${base}.exe`, `${base}.cmd`, `${base}.bat`] : [base]
  return (process.env.PATH ?? '')
    .split(path.delimiter)
    .some((folder) => folder !== '' && names.some((name) => fs.existsSync(path.join(folder, name))))
}
