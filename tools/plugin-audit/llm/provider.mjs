/**
 * Layer 2 audit provider supporting:
 * 1. Read-only Claude Code agent (`CLAUDE_CODE_OAUTH_TOKEN`) operating inside an isolated
 *    temp directory containing only stripped plugin source files. It is offered only Read, Grep
 *    and Glob, runs with `dontAsk` permissions, reads outside its working directory blocked, no
 *    hooks, MCP servers or slash commands, and an empty HOME and config directory of its own.
 * 2. Stateless HTTP LLM API (`NUMEN_AUDIT_LLM_API_KEY`, OpenAI-compatible or Anthropic).
 * Returns null when neither credential is configured so Layer 2 skips cleanly.
 */
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, isAbsolute, join, relative, resolve, sep } from 'node:path'

const DEFAULT_CLAUDE_MODEL = 'claude-sonnet-5-5'
const DEFAULT_OPENAI_URL = 'https://api.openai.com/v1/chat/completions'
const DEFAULT_OPENAI_MODEL = 'gpt-4o-mini'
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

const isAnthropicEndpoint = (rawUrl) => {
  try {
    const parsed = new URL(rawUrl)
    const host = parsed.hostname.toLowerCase()
    return (
      host === 'anthropic.com' ||
      host.endsWith('.anthropic.com') ||
      parsed.pathname.endsWith('/v1/messages')
    )
  } catch {
    return false
  }
}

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

const listToolUses = (events) =>
  events
    .filter((event) => event.type === 'assistant')
    .flatMap((event) => event.message?.content ?? [])
    .filter((block) => block?.type === 'tool_use')
    .map((block) => ({ name: block.name, input: block.input ?? {} }))

const isPermissionDenial = (event) =>
  event.type === 'permission_denied' || event.subtype === 'permission_denied'

const readAgentResult = (events) => {
  const result = events.findLast((event) => event.type === 'result')
  if (!result) throw new Error('Claude CLI stream has no result event')
  if ((result.permission_denials ?? []).length > 0 || events.some(isPermissionDenial)) {
    throw new Error('Claude agent was denied a tool call; the audit is incomplete')
  }
  if (result.is_error || typeof result.result !== 'string' || result.result.trim() === '') {
    throw new Error(`Claude CLI run ended without a result (${result.subtype ?? 'unknown'})`)
  }
  return result.result
}

const toSandboxPath = (sandboxDir, filePath) => {
  if (typeof filePath !== 'string') return null
  const rel = isAbsolute(filePath) ? relative(sandboxDir, filePath) : filePath
  return rel.split(sep).join('/').replace(/^\.\//, '')
}

/**
 * The share of the materialized files the agent opened with Read; files only matched by Grep or
 * Glob do not count.
 */
const measureCoverage = (sandboxDir, files, toolUses) => {
  const sizes = new Map(files.map((file) => [file.path, file.content.length]))
  const read = new Set(
    toolUses
      .filter((use) => use.name === 'Read')
      .map((use) => toSandboxPath(sandboxDir, use.input.file_path))
      .filter((path) => sizes.has(path)),
  )
  return {
    filesRead: read.size,
    filesTotal: files.length,
    charsRead: [...read].reduce((sum, path) => sum + sizes.get(path), 0),
    charsTotal: files.reduce((sum, file) => sum + file.content.length, 0),
  }
}

const clamp = (value, min, max) => Math.min(Math.max(value, min), max)

/**
 * The turn limit of one agent run: a full audit grows with the number of files, a diff audit
 * with the number of changed files. `cap`, when given, lowers the result.
 *
 * @param {{ mode: 'full' | 'diff', filesTotal: number, changedFiles: number, cap?: number | null }} input
 * @returns {number}
 */
export function computeMaxTurns({ mode, filesTotal, changedFiles, cap = null }) {
  const turns =
    mode === 'diff'
      ? clamp(15 + 3 * changedFiles, 20, 80)
      : clamp(20 + Math.ceil(filesTotal / 2), 30, 300)
  return cap === null ? turns : Math.min(turns, cap)
}

const createClaudeAgentProvider = (env, runner) => {
  const oauthToken = env.CLAUDE_CODE_OAUTH_TOKEN.trim()
  const model = env.NUMEN_AUDIT_LLM_MODEL?.trim() || DEFAULT_CLAUDE_MODEL
  const rawMaxTurns = Number.parseInt(env.NUMEN_AUDIT_LLM_MAX_TURNS ?? '', 10)
  const maxTurnsCap = Number.isInteger(rawMaxTurns) && rawMaxTurns > 0 ? rawMaxTurns : null

  const reviewFiles = async ({ system, user, files, mode = 'full', changedFiles = [] }) => {
    const workDir = mkdtempSync(join(tmpdir(), 'numen-plugin-audit-'))
    const sandboxDir = join(workDir, 'plugin')
    const homeDir = join(workDir, 'home')
    try {
      mkdirSync(sandboxDir)
      mkdirSync(homeDir)
      const written = writeSandboxFiles(sandboxDir, files)
      const maxTurns = computeMaxTurns({
        mode,
        filesTotal: written.length,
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
      const result = runner('claude', args, {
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
        coverage: measureCoverage(sandboxDir, written, listToolUses(events)),
        maxTurns,
      }
    } finally {
      rmSync(workDir, { recursive: true, force: true })
    }
  }

  return { kind: 'agent', model, reviewFiles }
}

const createHttpLlmProvider = (env, fetcher) => {
  const apiKey = env.NUMEN_AUDIT_LLM_API_KEY.trim()
  const url = env.NUMEN_AUDIT_LLM_URL?.trim() || DEFAULT_OPENAI_URL
  const model = env.NUMEN_AUDIT_LLM_MODEL?.trim() || DEFAULT_OPENAI_MODEL

  const complete = async ({ system, user }) => {
    if (isAnthropicEndpoint(url)) {
      const response = await fetcher(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'x-api-key': apiKey,
          'anthropic-version': '2023-06-01',
        },
        body: JSON.stringify({
          model,
          max_tokens: 2048,
          system,
          messages: [{ role: 'user', content: user }],
        }),
      })
      if (!response.ok) throw new Error(`LLM request failed with HTTP ${response.status}`)
      const body = await response.json()
      const text = body?.content?.find((block) => block?.type === 'text')?.text
      if (typeof text !== 'string') throw new Error('Anthropic response missing text content')
      return text
    }

    const response = await fetcher(url, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${apiKey}`,
      },
      body: JSON.stringify({
        model,
        temperature: 0,
        response_format: { type: 'json_object' },
        messages: [
          { role: 'system', content: system },
          { role: 'user', content: user },
        ],
      }),
    })
    if (!response.ok) throw new Error(`LLM request failed with HTTP ${response.status}`)
    const body = await response.json()
    const text = body?.choices?.[0]?.message?.content
    if (typeof text !== 'string')
      throw new Error('OpenAI-compatible response missing message content')
    return text
  }

  return { kind: 'http', model, complete }
}

/**
 * Creates a Layer 2 audit provider from environment variables, or returns null when unconfigured.
 * Uses the read-only Claude Code agent when CLAUDE_CODE_OAUTH_TOKEN is set; otherwise falls back
 * to HTTP API mode when NUMEN_AUDIT_LLM_API_KEY is set.
 *
 * @param {Record<string, string | undefined>} [env]
 * @param {{ fetcher?: typeof fetch, runner?: typeof spawnSync }} [deps]
 */
export function createLlmProvider(env = process.env, deps = {}) {
  const oauthToken = env.CLAUDE_CODE_OAUTH_TOKEN?.trim()
  if (oauthToken) {
    return createClaudeAgentProvider(env, deps.runner ?? spawnSync)
  }
  const apiKey = env.NUMEN_AUDIT_LLM_API_KEY?.trim()
  if (apiKey) {
    return createHttpLlmProvider(env, deps.fetcher ?? fetch)
  }
  return null
}
