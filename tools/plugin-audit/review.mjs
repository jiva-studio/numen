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
import { getPromptConfig, parseLlmResponse } from './llm/prompt.mjs'
import { createLlmProvider } from './llm/provider.mjs'

const readOption = (args, name) => (args.includes(name) ? args[args.indexOf(name) + 1] : null)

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
export async function reviewRequests({ requestsDir, outDir, provider, promptConfig }) {
  const reviewedPlugins = []
  const failedPlugins = []
  mkdirSync(outDir, { recursive: true })
  const names = readdirSync(requestsDir)
    .filter((name) => name.endsWith('.json'))
    .sort()
  for (const name of names) {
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
      const review = await provider.reviewFiles({
        system: promptConfig.systemPrompt,
        user: request.user,
        files: request.files,
        mode: request.mode,
        changedFiles: request.changedFiles,
      })
      const parsed = parseLlmResponse(review.result)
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
          },
          null,
          2,
        )}\n`,
      )
      reviewedPlugins.push(request.pluginId)
      console.log(`${request.pluginId}: ${parsed.status}`)
    } catch (error) {
      failedPlugins.push(request.pluginId)
      console.error(`${request.pluginId}: review failed: ${error.message}`)
    }
  }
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
