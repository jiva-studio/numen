/**
 * Layer 2 audit provider supporting:
 * 1. Read-only Claude Code agent (`CLAUDE_CODE_OAUTH_TOKEN`) operating inside an isolated
 *    temp directory containing only stripped plugin source files, with a fresh empty HOME.
 *    Read, Grep and Glob need no approval inside the working directory; in print mode a read
 *    outside it would need one and is denied.
 * 2. Stateless HTTP LLM API (`NUMEN_AUDIT_LLM_API_KEY`, OpenAI-compatible or Anthropic).
 * Returns null when neither credential is configured so Layer 2 skips cleanly.
 */
import { spawnSync } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join, resolve, sep } from 'node:path'

const DEFAULT_CLAUDE_MODEL = 'claude-sonnet-5-5'
const DEFAULT_CLAUDE_MAX_TURNS = 25
const DEFAULT_OPENAI_URL = 'https://api.openai.com/v1/chat/completions'
const DEFAULT_OPENAI_MODEL = 'gpt-4o-mini'
const DISALLOWED_AGENT_TOOLS = 'Bash,Write,Edit,WebFetch,WebSearch,NotebookEdit,Task,Agent'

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
  for (const file of files) {
    const target = resolve(sandboxDir, file.path)
    if (!target.startsWith(rootPrefix)) {
      throw new Error(`Refusing to materialize path outside sandbox: ${file.path}`)
    }
    mkdirSync(dirname(target), { recursive: true })
    writeFileSync(target, file.content, 'utf8')
  }
}

const extractClaudeResult = (stdout) => {
  const trimmed = stdout.trim()
  if (!trimmed) throw new Error('Claude CLI returned empty output')
  let envelope
  try {
    envelope = JSON.parse(trimmed)
  } catch {
    return trimmed
  }
  if (typeof envelope?.result === 'string' && envelope.result.trim() !== '') {
    return envelope.result
  }
  throw new Error('Claude CLI JSON output missing result field')
}

const createClaudeAgentProvider = (env, runner) => {
  const oauthToken = env.CLAUDE_CODE_OAUTH_TOKEN.trim()
  const model = env.NUMEN_AUDIT_LLM_MODEL?.trim() || DEFAULT_CLAUDE_MODEL
  const rawMaxTurns = Number.parseInt(env.NUMEN_AUDIT_LLM_MAX_TURNS ?? '', 10)
  const maxTurns =
    Number.isInteger(rawMaxTurns) && rawMaxTurns > 0 ? rawMaxTurns : DEFAULT_CLAUDE_MAX_TURNS

  const reviewFiles = async ({ system, user, files }) => {
    const workDir = mkdtempSync(join(tmpdir(), 'numen-plugin-audit-'))
    const sandboxDir = join(workDir, 'plugin')
    const homeDir = join(workDir, 'home')
    try {
      mkdirSync(sandboxDir)
      mkdirSync(homeDir)
      writeSandboxFiles(sandboxDir, files)
      const args = [
        '-p',
        '--model',
        model,
        '--max-turns',
        String(maxTurns),
        '--disallowedTools',
        DISALLOWED_AGENT_TOOLS,
        '--output-format',
        'json',
        '--system-prompt',
        system,
      ]
      const childEnv = {
        PATH: env.PATH ?? process.env.PATH ?? '',
        HOME: homeDir,
        CLAUDE_CODE_OAUTH_TOKEN: oauthToken,
      }
      const result = runner('claude', args, {
        cwd: sandboxDir,
        env: childEnv,
        input: user,
        encoding: 'utf8',
        maxBuffer: 16 * 1024 * 1024,
      })
      if (result.error) throw result.error
      if (result.status !== 0) {
        const stderr = (result.stderr ?? '').trim()
        throw new Error(`Claude CLI exited with code ${result.status}: ${stderr}`)
      }
      const text = extractClaudeResult(result.stdout ?? '')
      if (text.includes(oauthToken)) {
        throw new Error('Claude CLI result contains the OAuth token; refusing to publish it')
      }
      return text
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
