#!/usr/bin/env node
/**
 * Layer 2 of the plugin audit: runs the read-only agent on each review request that
 * `audit.mjs prepare` wrote and writes one result per plugin. It imports nothing outside
 * `llm/provider.mjs` and `llm/prompt.mjs`, so the review job runs it without a checkout.
 *
 * Usage:
 *   node review.mjs --requests <dir> --out <dir>
 *
 * Exits with code 1 after writing the results when any review failed.
 */
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { PART_CHARS, countPartChars, renderPart, splitIntoParts } from './llm/parts.mjs'
import {
  SUMMARY_PROMPT,
  getPromptConfig,
  parseLlmResponse,
  renderStaticFindings,
} from './llm/prompt.mjs'
import { createLlmProvider } from './llm/provider.mjs'

const readOption = (args, name) => (args.includes(name) ? args[args.indexOf(name) + 1] : null)

/** Agent runs at once, over the parts of every plugin. */
const PARALLEL_RUNS = 6
const STATUS_RANK = { pass: 0, warn: 1, fail: 2 }

/** Runs the functions given to it at most `limit` at a time. */
const createLimiter = (limit) => {
  let running = 0
  const waiting = []
  const release = () => {
    running -= 1
    waiting.shift()?.()
  }
  return async (task) => {
    if (running >= limit) await new Promise((resolve) => waiting.push(resolve))
    running += 1
    try {
      return await task()
    } finally {
      release()
    }
  }
}

/**
 * Reviews the code of `request` part by part, each part whole in the message, and joins the
 * verdicts: the worst status, every finding once, and one summary written from the parts.
 */
const reviewInParts = async ({ request, provider, systemPrompt, budget, limit }) => {
  const changed = new Set(request.changedFiles ?? [])
  const audited =
    request.mode === 'diff' ? request.files.filter((file) => changed.has(file.path)) : request.files
  const parts = splitIntoParts(audited, budget)
  if (parts.length === 0) throw new Error('the request holds no code to audit')
  const staticFindings = request.staticFindings ?? []
  const partPaths = parts.map((part) => new Set(part.map((piece) => piece.path)))
  // A static finding goes to every part that holds its file, and to the first part when none does.
  const getPartFindings = (index) =>
    staticFindings.filter(
      (finding) =>
        partPaths[index].has(finding.file) ||
        (index === 0 && !partPaths.some((paths) => paths.has(finding.file))),
    )
  const run = (user) =>
    limit(() =>
      provider.reviewFiles({
        system: systemPrompt,
        user,
        files: request.files,
        mode: request.mode,
        changedFiles: request.changedFiles,
      }),
    )
  const reviews = await Promise.all(
    parts.map(async (part, index) => {
      const review = await run(
        [
          request.user,
          renderStaticFindings(getPartFindings(index)),
          renderPart(part, index + 1, parts.length),
        ].join('\n\n'),
      )
      return { ...parseLlmResponse(review.result), maxTurns: review.maxTurns }
    }),
  )
  const status = reviews
    .map((review) => review.status)
    .reduce((worst, one) => (STATUS_RANK[one] > STATUS_RANK[worst] ? one : worst), 'pass')
  const seen = new Set()
  const findings = reviews
    .flatMap((review) => review.findings)
    .filter((finding) => {
      const key = `${finding.file}:${finding.line}:${finding.message}`
      if (seen.has(key)) return false
      seen.add(key)
      return true
    })
  // A finding judged harmful in any part stays harmful.
  const staticVerdicts = new Map()
  for (const verdict of reviews.flatMap((review) => review.staticVerdicts)) {
    if (staticVerdicts.get(verdict.id)?.verdict !== 'harmful')
      staticVerdicts.set(verdict.id, verdict)
  }
  let summary = reviews[0].summary
  if (reviews.length > 1) {
    const verdicts = reviews.map(
      (review, index) => `Verdict ${index + 1}: ${review.status}. ${review.summary}`,
    )
    const answer = await run(
      [request.user, '', SUMMARY_PROMPT, `Worst status: ${status}`, ...verdicts].join('\n'),
    )
    summary = parseLlmResponse(answer.result).summary
  }
  const charsTotal = audited.reduce((sum, file) => sum + file.content.length + 1, 0)
  return {
    status,
    summary,
    findings,
    staticVerdicts: [...staticVerdicts.values()],
    parts: parts.length,
    maxTurns: Math.max(0, ...reviews.map((review) => review.maxTurns)),
    coverage: {
      filesRead: new Set(parts.flat().map((piece) => piece.path)).size,
      filesTotal: audited.length,
      charsRead: Math.min(countPartChars(parts), charsTotal),
      charsTotal,
    },
  }
}

/**
 * Reviews every request file in `requestsDir` and writes `<outDir>/<plugin-id>.json` for each
 * review that succeeded.
 *
 * @param {object} options
 * @param {string} options.requestsDir
 * @param {string} options.outDir
 * @param {{ model: string, reviewFiles: Function } | null} options.provider
 * @param {{ systemPrompt: string, promptVersion: string }} options.promptConfig
 * @returns {Promise<{ reviewedPlugins: string[], failedPlugins: string[] }>}
 */
export async function reviewRequests({
  requestsDir,
  outDir,
  provider,
  promptConfig,
  budget = PART_CHARS,
}) {
  const reviewedPlugins = []
  const failedPlugins = []
  mkdirSync(outDir, { recursive: true })
  const names = readdirSync(requestsDir)
    .filter((name) => name.endsWith('.json'))
    .sort()
  const limit = createLimiter(PARALLEL_RUNS)
  const reviewOne = async (name) => {
    const request = JSON.parse(readFileSync(join(requestsDir, name), 'utf8'))
    try {
      if (!provider) throw new Error('CLAUDE_CODE_OAUTH_TOKEN is not set')
      if (request.promptVersion !== promptConfig.promptVersion) {
        throw new Error(
          `prompt version ${promptConfig.promptVersion} differs from ${request.promptVersion} the audit was planned with; set NUMEN_AUDIT_PROMPT_VERSION for a custom prompt`,
        )
      }
      if (request.model !== provider.model) {
        throw new Error(`model ${provider.model} differs from ${request.model}`)
      }
      const review = await reviewInParts({
        request,
        provider,
        systemPrompt: promptConfig.systemPrompt,
        budget,
        limit,
      })
      const parsed = {
        status: review.status,
        summary: review.summary,
        findings: review.findings,
        staticVerdicts: review.staticVerdicts,
      }
      writeFileSync(
        join(outDir, name),
        `${JSON.stringify(
          {
            pluginId: request.pluginId,
            ...parsed,
            model: provider.model,
            modelName: provider.modelName,
            promptVersion: promptConfig.promptVersion,
            coverage: review.coverage,
            maxTurns: review.maxTurns,
            parts: review.parts,
          },
          null,
          2,
        )}\n`,
      )
      reviewedPlugins.push(request.pluginId)
      console.log(`${request.pluginId}: ${parsed.status} (${review.parts} part(s))`)
    } catch (error) {
      failedPlugins.push(request.pluginId)
      console.error(`${request.pluginId}: review failed: ${error.message}`)
    }
  }
  await Promise.all(names.map(reviewOne))
  reviewedPlugins.sort()
  failedPlugins.sort()
  return { reviewedPlugins, failedPlugins }
}

const main = async () => {
  const args = process.argv.slice(2)
  const requestsDir = readOption(args, '--requests')
  const outDir = readOption(args, '--out')
  if (!requestsDir || !outDir) throw new Error('usage: review.mjs --requests <dir> --out <dir>')
  const { failedPlugins } = await reviewRequests({
    requestsDir,
    outDir,
    provider: createLlmProvider(),
    promptConfig: getPromptConfig(),
  })
  if (failedPlugins.length > 0) process.exitCode = 1
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
