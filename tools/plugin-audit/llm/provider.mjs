/**
 * Layer 2 audit provider: a read-only Claude Code agent (`CLAUDE_CODE_OAUTH_TOKEN`) operating
 * inside an isolated temp directory containing only stripped plugin source files. It is offered
 * only Read, Grep and Glob, runs with `dontAsk` permissions, reads outside its working directory
 * blocked, no hooks, MCP servers or slash commands, and an empty HOME and config directory of its
 * own.
 */
import { spawn } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve, sep } from 'node:path'

export const DEFAULT_CLAUDE_MODEL = 'claude-sonnet-5-5'
const DEFAULT_CLAUDE_MODEL_NAME = 'Claude Sonnet 5.5'
const AGENT_TOOLS = ['Read', 'Grep', 'Glob']
const DISALLOWED_AGENT_TOOLS = 'Agent,Bash,Write,Edit,WebFetch,WebSearch,NotebookEdit,mcp__*'
const AGENT_SETTINGS = JSON.stringify({
  disableAllHooks: true,
  permissions: {
    blockReadsOutsideWorkingDirectories: true,
    denyInsteadOfPrompting: true,
    deny: ['Read(//proc/**)', 'Read(//sys/**)', 'Read(//dev/**)', 'Read(//etc/**)'],
  },
})
const AGENT_CONFIG_FILE = /(?:^|\/)(?:\.claude(?:\/|$)|CLAUDE(?:\.local)?\.md$)/i

const writeSandboxFiles = (sandboxDir, files) => {
  const rootPrefix = `${resolve(sandboxDir)}${sep}`
  const written = []
  for (const file of files) {
    if (AGENT_CONFIG_FILE.test(file.path)) continue
    const target = resolve(sandboxDir, file.path)
    if (!target.startsWith(rootPrefix)) {
      throw new Error(`Refusing to materialize path outside sandbox: ${file.path}`)
    }
    mkdirSync(dirname(target), { recursive: true })
    writeFileSync(target, file.content, 'utf8')
    written.push(file)
  }
  return written
}

const parseStreamEvents = (stdout) =>
  stdout
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => {
      try {
        return JSON.parse(line)
      } catch {
        throw new Error('Claude CLI stream contains a line that is not JSON')
      }
    })

const assertAgentInit = (events) => {
  const init = events.find((event) => event.type === 'system' && event.subtype === 'init')
  if (!init) throw new Error('Claude CLI stream has no init event')
  const tools = [...(init.tools ?? [])].sort()
  if (tools.join(',') !== [...AGENT_TOOLS].sort().join(',')) {
    throw new Error(
      `Claude agent was offered tools other than Read, Grep, Glob: ${tools.join(', ')}`,
    )
  }
  if ((init.mcp_servers ?? []).length > 0) {
    throw new Error('Claude agent started with MCP servers')
  }
}

const isPermissionDenial = (event) =>
  event.type === 'permission_denied' || event.subtype === 'permission_denied'

const describeDenial = (denial) =>
  `${denial.tool_name ?? 'unknown tool'} ${JSON.stringify(denial.tool_input ?? {})}`

const readAgentResult = (events) => {
  const result = events.findLast((event) => event.type === 'result')
  if (!result) throw new Error('Claude CLI stream has no result event')
  const denials = result.permission_denials ?? []
  if (denials.length > 0 || events.some(isPermissionDenial)) {
    const calls = denials.map(describeDenial).join('; ')
    throw new Error(
      `Claude agent was denied a tool call; the audit is incomplete${calls ? `: ${calls}` : ''}`,
    )
  }
  if (result.is_error || typeof result.result !== 'string' || result.result.trim() === '') {
    throw new Error(`Claude CLI run ended without a result (${result.subtype ?? 'unknown'})`)
  }
  return result.result
}

const clamp = (value, min, max) => Math.min(Math.max(value, min), max)
const FULL_AUDIT_TURNS = 40

/**
 * The turn limit of one agent run. The code to audit is in the message, so the turns are for
 * following calls into the other files: a fixed number in a full audit, more as more files
 * changed in a diff audit. `cap`, when given, lowers the result.
 *
 * @param {{ mode: 'full' | 'diff', changedFiles: number, cap?: number | null }} input
 * @returns {number}
 */
export function computeMaxTurns({ mode, changedFiles, cap = null }) {
  const turns = mode === 'diff' ? clamp(15 + 3 * changedFiles, 20, 80) : FULL_AUDIT_TURNS
  return cap === null ? turns : Math.min(turns, cap)
}

/** The model the agent runs, from `NUMEN_AUDIT_LLM_MODEL` or the default. */
export const getAgentModel = (env = process.env) =>
  env.NUMEN_AUDIT_LLM_MODEL?.trim() || DEFAULT_CLAUDE_MODEL

/**
 * The name people know the model by, set beside the model: `NUMEN_AUDIT_LLM_MODEL_NAME` for
 * `NUMEN_AUDIT_LLM_MODEL`, the default name for the default model, otherwise the model id.
 */
export const getAgentModelName = (env = process.env) => {
  if (!env.NUMEN_AUDIT_LLM_MODEL?.trim()) return DEFAULT_CLAUDE_MODEL_NAME
  return env.NUMEN_AUDIT_LLM_MODEL_NAME?.trim() || getAgentModel(env)
}

/**
 * Runs `command` with `input` on its standard input and resolves to its exit status and output,
 * so several agent runs can go at once.
 */
export const runCommand = (command, args, { cwd, env, input }) =>
  new Promise((resolvePromise) => {
    const child = spawn(command, args, { cwd, env, stdio: ['pipe', 'pipe', 'pipe'] })
    const stdout = []
    const stderr = []
    child.stdout.on('data', (chunk) => stdout.push(chunk))
    child.stderr.on('data', (chunk) => stderr.push(chunk))
    child.on('error', (error) => resolvePromise({ error, status: null, stdout: '', stderr: '' }))
    child.on('close', (status) =>
      resolvePromise({
        status,
        stdout: Buffer.concat(stdout).toString('utf8'),
        stderr: Buffer.concat(stderr).toString('utf8'),
      }),
    )
    child.stdin.end(input)
  })

const createClaudeAgentProvider = (env, runner) => {
  const oauthToken = env.CLAUDE_CODE_OAUTH_TOKEN.trim()
  const model = getAgentModel(env)
  const rawMaxTurns = Number.parseInt(env.NUMEN_AUDIT_LLM_MAX_TURNS ?? '', 10)
  const maxTurnsCap = Number.isInteger(rawMaxTurns) && rawMaxTurns > 0 ? rawMaxTurns : null

  const reviewFiles = async ({ system, user, files, mode = 'full', changedFiles = [] }) => {
    const workDir = mkdtempSync(join(tmpdir(), 'numen-plugin-audit-'))
    const sandboxDir = join(workDir, 'plugin')
    const homeDir = join(workDir, 'home')
    try {
      mkdirSync(sandboxDir)
      mkdirSync(homeDir)
      writeSandboxFiles(sandboxDir, files)
      const maxTurns = computeMaxTurns({
        mode,
        changedFiles: changedFiles.length,
        cap: maxTurnsCap,
      })
      const args = [
        '-p',
        '--model',
        model,
        '--max-turns',
        String(maxTurns),
        '--tools',
        AGENT_TOOLS.join(','),
        '--disallowedTools',
        DISALLOWED_AGENT_TOOLS,
        '--permission-mode',
        'dontAsk',
        '--strict-mcp-config',
        '--setting-sources',
        'user',
        '--settings',
        AGENT_SETTINGS,
        '--disable-slash-commands',
        '--output-format',
        'stream-json',
        '--verbose',
        '--system-prompt',
        system,
      ]
      const childEnv = {
        PATH: env.PATH ?? process.env.PATH ?? '',
        HOME: homeDir,
        CLAUDE_CONFIG_DIR: homeDir,
        CLAUDE_CODE_OAUTH_TOKEN: oauthToken,
        CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC: '1',
        DISABLE_AUTOUPDATER: '1',
        DISABLE_TELEMETRY: '1',
        DISABLE_ERROR_REPORTING: '1',
      }
      const result = await runner('claude', args, {
        cwd: sandboxDir,
        env: childEnv,
        input: user,
        encoding: 'utf8',
        maxBuffer: 64 * 1024 * 1024,
      })
      if (result.error) throw result.error
      if (result.status !== 0) {
        const stderr = (result.stderr ?? '').trim()
        throw new Error(`Claude CLI exited with code ${result.status}: ${stderr}`)
      }
      const events = parseStreamEvents(result.stdout ?? '')
      assertAgentInit(events)
      const text = readAgentResult(events)
      if (text.includes(oauthToken)) {
        throw new Error('Claude CLI result contains the OAuth token; refusing to publish it')
      }
      return {
        result: text,
        maxTurns,
      }
    } finally {
      rmSync(workDir, { recursive: true, force: true })
    }
  }

  return { kind: 'agent', model, modelName: getAgentModelName(env), reviewFiles }
}

/**
 * Creates the Layer 2 audit agent from environment variables, or returns null when
 * `CLAUDE_CODE_OAUTH_TOKEN` is not set.
 *
 * @param {Record<string, string | undefined>} [env]
 * @param {{ runner?: typeof runCommand }} [deps]
 */
export function createLlmProvider(env = process.env, deps = {}) {
  const oauthToken = env.CLAUDE_CODE_OAUTH_TOKEN?.trim()
  return oauthToken ? createClaudeAgentProvider(env, deps.runner ?? runCommand) : null
}
