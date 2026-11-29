/**
 * A server of its own for one scenario: the debug binary of the editor or of the flashcards window
 * on a port the system gives, with its own certificate, state folders and log, and the stand-ins the
 * e2e server has, so nothing reaches the network. Only the binary and the plugins are shared with
 * the other servers.
 */
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { createHash, X509Certificate } from 'node:crypto'
import fs from 'node:fs'
import http from 'node:http'
import https from 'node:https'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { STAND_IN_CONNECTION, STAND_IN_MODEL, startStandIns } from '../../../e2e/desktop/scripts/stand-ins.mjs'
import { freeFromRemoval, holdForRemoval } from './reaper.js'
import { applyEnvironment, type EnvironmentSetting, type EnvironmentTargets } from './environment.js'
import { KEY_FILE_SETTINGS, writeSeedKeys, type IdentityComputer, type IdentitySeed } from './identity-seed.js'
import type { Application } from './rules.js'
import type { JsonObject } from '../../../e2e/desktop/tests/support/json.js'

const here = path.dirname(fileURLToPath(import.meta.url))
const REPO_ROOT = path.resolve(here, '../../../..')
const EXECUTABLE_SUFFIX = process.platform === 'win32' ? '.exe' : ''
const BINARIES = {
  editor: path.join(REPO_ROOT, `apps/desktop/numen-debug${EXECUTABLE_SUFFIX}`),
  flashcards: path.join(REPO_ROOT, `apps/desktop/numen-flashcards-debug${EXECUTABLE_SUFFIX}`),
} as const
const ARTICLE = path.join(REPO_ROOT, 'tests/e2e/desktop/fixtures/article.html')
const HOST = '127.0.0.1'
/** The connection of the Numen agent the chat answers through; its row names the stand-in model of the stand-in connection. */
const STAND_IN_AGENT_CONNECTION = 'c57a4d101'
/**
 * Each agent program a scenario installs: the place in the home folder it is put at, and the variable that names it to
 * its plugin, so that a program of the machine the run is on is never started. The stand-in answers nothing: only its
 * presence is looked for.
 */
const INSTALLED_PROGRAMS: Readonly<Record<string, { place: string; variable: string } | undefined>> = {
  'Claude Code': { place: `.local/bin/claude${EXECUTABLE_SUFFIX}`, variable: 'NUMEN_CLAUDE_COMMAND' },
}
/** The models and runtimes the application downloads; one folder for every live scenario, so they are fetched once. */
const LIVE_MODELS_DIR = path.join(os.homedir(), '.cache', 'numen-acceptance', 'models')
const STATE_FOLDERS = ['config', 'cache', 'data', 'state', 'home'] as const

const getFreePort = (): Promise<number> =>
  new Promise((resolve, reject) => {
    const probe = net.createServer()
    probe.once('error', reject)
    probe.listen(0, HOST, () => {
      const { port } = probe.address() as net.AddressInfo
      probe.close(() => resolve(port))
    })
  })

const getTargets = (state: string, updateUrl: string): EnvironmentTargets => ({
  origin: new URL(updateUrl).origin,
  embeddingHoldFile: path.join(state, 'embedding-hold'),
})

const escapeHtml = (text: string): string => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

const startPageProxy = async (readPageText: (address: string) => string | undefined): Promise<http.Server> => {
  const proxy = http.createServer((request, response) => {
    const host = (request.headers.host ?? '').replace(/:\d+$/, '')
    if (host !== 'numen.dev') {
      response.writeHead(404).end()
      return
    }
    const page = fs.readFileSync(ARTICLE, 'utf8')
    const text = readPageText(request.url ?? '')
    const body = text === undefined ? page : page.replace(/<p>[\s\S]*?<\/p>/, () => `<p>${escapeHtml(text)}</p>`)
    response.writeHead(200, { 'content-type': 'text/html; charset=utf-8' }).end(body)
  })
  await new Promise<void>((resolve, reject) => {
    proxy.once('error', reject)
    proxy.listen(0, HOST, resolve)
  })
  return proxy
}

export interface ServerOptions {
  readonly application: Application
  readonly vault: string
  readonly readPageText: (address: string) => string | undefined
  readonly environment: readonly EnvironmentSetting[]
  readonly programs: readonly string[]
  readonly isLive: boolean
  readonly pluginSettings: Readonly<Record<string, Readonly<Record<string, string | number | boolean>>>>
  readonly hasPlaintextKeyFile: boolean
  readonly identity?: { readonly computer: IdentityComputer; readonly seed: IdentitySeed }
}

interface Services {
  readonly standIns: { close: () => void; chatUrl: string; updateUrl: string } | undefined
  readonly proxy: http.Server | undefined
  readonly mcpPort: number
}

export class Server {
  private child: ChildProcess | undefined

  getPid(): number | undefined {
    return this.child?.pid
  }

  private baseURL = ''
  private publicKeyHash = ''
  private readonly programVariables: Record<string, string> = {}

  private constructor(
    private readonly options: ServerOptions,
    private readonly state: string,
    private readonly services: Services,
  ) {}

  /** Starts the binary of the application with the vault of the options as the vault it opens; a live scenario starts no stand-ins. */
  static async start(options: ServerOptions): Promise<Server> {
    const state = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'numen-state-')))
    holdForRemoval('dir', state)
    const standIns = options.isLive ? undefined : await startStandIns()
    const proxy = options.isLive ? undefined : await startPageProxy(options.readPageText)
    const server = new Server(options, state, { standIns, proxy, mcpPort: await getFreePort() })
    try {
      for (const name of STATE_FOLDERS) fs.mkdirSync(path.join(state, name))
      fs.mkdirSync(path.join(state, 'home', 'run'))
      server.writeSettings(standIns)
      for (const program of options.programs) server.installProgram(program)
      if (!options.isLive || options.environment.length > 0) await server.setEnvironment(options.environment)
      await server.launch(server.getStartFlags(true))
    } catch (error) {
      await server.stop()
      throw error
    }
    return server
  }

  getBaseURL(): string {
    return this.baseURL
  }

  /** The first message of a stream of the debug server: what the application holds when the call is made. */
  readStreamHead(method: string, request: object): Promise<JsonObject> {
    return this.readStreamUntil(method, request, () => true)
  }

  readStreamUntil(
    method: string,
    request: object,
    accepts: (message: JsonObject) => boolean,
    signal?: AbortSignal,
  ): Promise<JsonObject> {
    return new Promise((resolve, reject) => {
      const origin = new URL(this.baseURL)
      const json = Buffer.from(JSON.stringify(request))
      const header = Buffer.alloc(5)
      header.writeUInt32BE(json.length, 1)
      const call = https.request(
        {
          host: origin.hostname,
          port: Number(origin.port),
          path: `/numen.v1.${method}`,
          method: 'POST',
          ca: fs.readFileSync(path.join(this.state, 'cert.pem')),
          headers: { 'Content-Type': 'application/connect+json' },
          signal,
        },
        (answer) => {
          if (answer.statusCode !== 200) {
            call.destroy()
            reject(new Error(`${method} answered ${answer.statusCode}`))
            return
          }
          let received: Buffer = Buffer.alloc(0)
          answer.on('data', (chunk: Buffer) => {
            received = Buffer.concat([received, chunk])
            try {
              while (received.length >= 5) {
                const end = 5 + received.readUInt32BE(1)
                if (received.length < end) break
                if (received[0] !== 0) throw new Error(`${method} ended before a matching message`)
                const message = JSON.parse(received.subarray(5, end).toString()) as JsonObject
                if (accepts(message)) {
                  resolve(message)
                  call.destroy()
                  return
                }
                received = received.subarray(end)
              }
            } catch (error) {
              reject(error)
              call.destroy()
            }
          })
          answer.on('end', () => reject(new Error(`${method} ended before a matching message`)))
          answer.on('error', reject)
        },
      )
      call.setTimeout(10_000, () => call.destroy(new Error(`${method} gave no message in 10 s`)))
      call.on('error', reject)
      call.end(Buffer.concat([header, json]))
    })
  }

  /** The address of the release feed the updater plugin asks. */
  getUpdateUrl(): string {
    return this.getStandIns().updateUrl
  }

  /** Makes the folder dialog answer with the folder, which the command Create vault asks for. */
  writeFolderChoice(folder: string): void {
    fs.writeFileSync(path.join(this.state, 'folder-choice.txt'), folder)
  }

  private getStandIns(): NonNullable<Services['standIns']> {
    if (this.services.standIns === undefined) throw new Error('a live scenario has no stand-ins')
    return this.services.standIns
  }

  private installProgram(name: string): void {
    const program = INSTALLED_PROGRAMS[name]
    if (program === undefined) {
      throw new Error(`no stand-in of the program "${name}": use ${Object.keys(INSTALLED_PROGRAMS).join(', ')}`)
    }
    if (this.options.isLive) {
      const command = path.basename(program.place)
      const isFound = (process.env.PATH ?? '')
        .split(path.delimiter)
        .some((folder) => folder !== '' && fs.existsSync(path.join(folder, command)))
      if (!isFound) throw new Error(`the program "${name}" is not installed on this computer: "${command}" is not on the PATH`)
      return
    }
    const target = path.join(this.state, 'home', program.place)
    fs.mkdirSync(path.dirname(target), { recursive: true })
    fs.writeFileSync(target, '#!/bin/sh\nexit 0\n', { mode: 0o755 })
    this.programVariables[program.variable] = target
  }

  /** Puts the settings of the environment in force in the stand-ins of this server. */
  async setEnvironment(settings: readonly EnvironmentSetting[]): Promise<void> {
    await applyEnvironment(settings, getTargets(this.state, this.getStandIns().updateUrl))
  }

  /** The hash that makes Chromium trust the certificate of this server alone. */
  getPublicKeyHash(): string {
    return this.publicKeyHash
  }

  readLog(): string {
    const serverLog = fs.readFileSync(path.join(this.state, 'server.log'), 'utf8')
    const folder = path.join(this.getSettingsFolder(), 'logs')
    if (!fs.existsSync(folder)) return serverLog
    const files = fs.readdirSync(folder).filter((name) => name.endsWith('.jsonl')).sort()
    return [serverLog, ...files.map((name) => `--- ${name}\n${fs.readFileSync(path.join(folder, name), 'utf8')}`)].join('\n')
  }

  /** Ends the binary and starts it again over the same state, which opens the vault it had open. */
  async restart(): Promise<void> {
    await this.end()
    await this.launch(this.getStartFlags(false))
  }

  /** Ends the binary and removes everything it kept. */
  async stop(): Promise<void> {
    try {
      await this.end()
    } finally {
      this.services.standIns?.close()
      this.services.proxy?.close()
      fs.rmSync(this.state, { recursive: true, force: true })
      freeFromRemoval('dir', this.state)
    }
  }

  private getStartFlags(isFirst: boolean): string[] {
    if (this.options.application === 'flashcards') return [`-debug-vault=${this.options.vault}`]
    const mockMl = this.options.isLive ? [] : ['-debug-mock-ml']
    const common = [...mockMl, `-debug-folder-file=${path.join(this.state, 'folder-choice.txt')}`]
    return isFirst ? [`-vault=${this.options.vault}`, ...common] : common
  }

  private getSettingsFolder(): string {
    return process.platform === 'darwin'
      ? path.join(this.state, 'home', 'Library', 'Application Support', 'numen')
      : path.join(this.state, 'config', 'numen')
  }

  readPluginSetting(pluginId: string, setting: string): unknown {
    const saved = JSON.parse(fs.readFileSync(path.join(this.getSettingsFolder(), 'numen.json'), 'utf8')) as Partial<
      Record<string, Record<string, unknown>>
    >
    return saved[pluginId]?.[setting]
  }

  private writeSettings(standIns: Services['standIns']): void {
    const folder = this.getSettingsFolder()
    fs.mkdirSync(folder, { recursive: true })
    if (this.options.identity !== undefined) writeSeedKeys(folder, this.options.identity.computer, this.options.identity.seed)
    const settings = standIns === undefined ? this.getLiveSettings() : {
      v: 1,
      connections: [
        {
          id: STAND_IN_CONNECTION,
          type: 'md.numen.connections.llm/openai-compatible',
          name: 'Stand-in',
          revision: 1,
          fields: { baseUrl: standIns.chatUrl },
        },
        {
          id: STAND_IN_AGENT_CONNECTION,
          type: 'md.numen.agents.numen/numen',
          name: 'Numen agent',
          revision: 1,
          fields: {},
        },
      ],
      'md.numen.agents.claude': { enabled: false },
      'md.numen.agents.codex': { enabled: false },
      'md.numen.agents.antigravity': { enabled: false },
      'md.numen.agents.acp': { enabled: false },
      'md.numen.views.agent.chat': {
        connections: [{ connection: STAND_IN_AGENT_CONNECTION, model: `${STAND_IN_CONNECTION}|${STAND_IN_MODEL}` }],
      },
      ...(this.options.application === 'editor'
        ? {
            'md.numen.tools.updater': { channel: 'custom', endpoint: standIns.updateUrl },
            'md.numen.agents.mcp.server': { port: this.services.mcpPort },
            // The scenarios write short notes, and a piece shorter than 40 characters gets no vector by default.
            'md.numen.engines.embeddings': { minChunkLength: 0 },
          }
        : {}),
    }
    const keyFile = this.options.hasPlaintextKeyFile || this.options.identity !== undefined ? KEY_FILE_SETTINGS : {}
    fs.writeFileSync(path.join(folder, 'numen.json'), JSON.stringify({ ...settings, ...keyFile, ...this.options.pluginSettings }, null, 2))
  }

  private getLiveSettings() {
    return {
      v: 1,
      ...(this.options.application === 'editor'
        ? {
            'md.numen.agents.mcp.server': { port: this.services.mcpPort },
            'md.numen.engines.embeddings': { minChunkLength: 0 },
          }
        : {}),
    }
  }

  private async launch(flags: readonly string[]): Promise<void> {
    const certificate = path.join(this.state, 'cert.pem')
    const log = fs.openSync(path.join(this.state, 'server.log'), 'a')
    const proxyAddress = this.services.proxy?.address() as net.AddressInfo | undefined
    const editorEnv =
      this.options.application === 'editor' && proxyAddress !== undefined
        ? { NUMEN_TEST_MOCK_ML: 'true', HTTP_PROXY: `http://${HOST}:${proxyAddress.port}`, NO_PROXY: HOST }
        : {}
    const child = spawn(BINARIES[this.options.application], [`-debug-http-addr=${HOST}:0`, ...flags], {
      stdio: ['ignore', 'pipe', log],
      env: {
        ...process.env,
        XDG_CONFIG_HOME: path.join(this.state, 'config'),
        XDG_CACHE_HOME: path.join(this.state, 'cache'),
        XDG_DATA_HOME: path.join(this.state, 'data'),
        XDG_STATE_HOME: path.join(this.state, 'state'),
        HOME: path.join(this.state, 'home'),
        ...(process.platform === 'win32'
          ? {
              APPDATA: path.join(this.state, 'config'),
              LOCALAPPDATA: path.join(this.state, 'data'),
              USERPROFILE: path.join(this.state, 'home'),
            }
          : {}),
        // The run has no session bus and no Secret Service, so the keys of its connections are kept in a file.
        XDG_RUNTIME_DIR: path.join(this.state, 'home', 'run'),
        DBUS_SESSION_BUS_ADDRESS: '',
        ...editorEnv,
        ...(this.options.isLive
          ? { NUMEN_MODELS_DIR: process.env.NUMEN_MODELS_DIR ?? LIVE_MODELS_DIR }
          : { NUMEN_TEST_MOCK_EMBED_HOLD_FILE: path.join(this.state, 'embedding-hold') }),
        NUMEN_PLUGINS_PATH: path.join(REPO_ROOT, 'plugins'),
        NUMEN_DEBUG_TLS_CERT: certificate,
        NUMEN_DEBUG_TLS_KEY: path.join(this.state, 'key.pem'),
        ...this.programVariables,
      },
    })
    this.child = child
    if (child.pid !== undefined) holdForRemoval('pid', child.pid)
    child.once('close', () => fs.closeSync(log))
    const port = await new Promise<string>((resolve, reject) => {
      let text = ''
      child.stdout?.on('data', (chunk: Buffer) => {
        text += chunk.toString()
        fs.writeSync(log, chunk)
        const found = /listening on https:\/\/127\.0\.0\.1:(\d+)/.exec(text)
        if (found?.[1]) resolve(found[1])
      })
      child.once('error', reject)
      child.once('exit', (code, signal) => reject(new Error(`the server ended on its own (code ${code}, signal ${signal})`)))
    })
    this.baseURL = `https://${HOST}:${port}`
    const publicKey = new X509Certificate(fs.readFileSync(certificate)).publicKey
    this.publicKeyHash = createHash('sha256').update(publicKey.export({ type: 'spki', format: 'der' })).digest('base64')
  }

  private async end(): Promise<void> {
    const child = this.child
    this.child = undefined
    if (child === undefined || child.exitCode !== null) return
    child.removeAllListeners('exit')
    const ended = new Promise((resolve) => child.once('exit', resolve))
    if (process.platform === 'win32' && child.pid !== undefined) {
      try {
        execFileSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], { stdio: 'ignore' })
      } catch {
        child.kill()
      }
    } else {
      child.kill('SIGTERM')
    }
    await ended
    if (child.pid !== undefined) freeFromRemoval('pid', child.pid)
  }
}
