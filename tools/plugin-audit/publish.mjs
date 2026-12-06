#!/usr/bin/env node
/**
 * The last step of the plugin audit: turns each plugin that `prepare.mjs` planned and
 * `review.mjs` reviewed into a record and writes the histories and the summary index.
 *
 * Usage:
 *   node tools/plugin-audit/publish.mjs --work <dir> --reviews <dir> --out <dir>
 *                                       [--audits <audits.json>]
 *
 * Outputs:
 *   <out>/catalog/<plugin-id>/audit.json   updated per-plugin audit histories
 *   <out>/registry/audits.json             combined summary index for plugin-registry
 *
 * Exits with code 1 after writing the outputs when the audit of any plugin failed.
 */
import { appendFileSync, existsSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  buildAuditSummary,
  prependAuditRecord,
  writeAuditsIndex,
  writePluginHistory,
} from './history.mjs'
import { mergeAuditResults } from './llm/merge.mjs'
import { parseLlmResponse } from './llm/prompt.mjs'

/** The file of `<work>/prepared` that lists the plugins `prepare.mjs` could not plan. */
export const FAILED_FILE = 'failed.json'

const readOption = (args, name) => (args.includes(name) ? args[args.indexOf(name) + 1] : null)

const readJson = (file) => JSON.parse(readFileSync(file, 'utf8'))

/**
 * Turns each prepared plugin and its review into a record, writes the updated histories and the
 * summary index to `outDir`. A prepared `failure` is recorded as it is. A plugin without a review
 * result gets no record, so the next run audits it again.
 *
 * @returns {{ updatedPlugins: string[], failedPlugins: string[] }}
 */
export function publishAudits({
  preparedDir,
  reviewsDir,
  outDir,
  existingAudits = { plugins: {} },
}) {
  const summariesById = { ...(existingAudits.plugins ?? {}) }
  const updatedPlugins = []
  const failedPlugins = existsSync(join(preparedDir, FAILED_FILE))
    ? [...readJson(join(preparedDir, FAILED_FILE))]
    : []

  const names = readdirSync(preparedDir)
    .filter((name) => name.endsWith('.json') && name !== FAILED_FILE)
    .sort()
  for (const name of names) {
    const { pluginId, history, record, failure } = readJson(join(preparedDir, name))
    if (failure) {
      const updatedHistory = prependAuditRecord(history, failure)
      writePluginHistory(outDir, updatedHistory)
      summariesById[pluginId] = buildAuditSummary(updatedHistory)
      updatedPlugins.push(pluginId)
      console.log(`${pluginId}: fail (${failure.summary})`)
      continue
    }
    if (!record) {
      if (history.records.length > 0) summariesById[pluginId] = buildAuditSummary(history)
      continue
    }
    const reviewFile = join(reviewsDir, name)
    if (!existsSync(reviewFile)) {
      failedPlugins.push(pluginId)
      console.error(`${pluginId}: audit failed: no review result`)
      continue
    }
    const review = readJson(reviewFile)
    const parsed = parseLlmResponse(
      JSON.stringify({ status: review.status, summary: review.summary, findings: review.findings }),
    )
    const merged = mergeAuditResults(
      { findings: record.staticFindings },
      { ...parsed, model: review.model, promptVersion: review.promptVersion },
    )
    const updatedHistory = prependAuditRecord(history, {
      version: record.version,
      commit: record.commit,
      auditedAt: record.auditedAt,
      status: merged.status,
      mode: record.mode,
      promptVersion: merged.promptVersion,
      model: merged.model,
      summary: merged.summary,
      findings: merged.findings,
      signals: record.signals,
      permissions: record.permissions,
      coverage: review.coverage,
      maxTurns: review.maxTurns,
    })
    writePluginHistory(outDir, updatedHistory)
    summariesById[pluginId] = buildAuditSummary(updatedHistory)
    updatedPlugins.push(pluginId)
    console.log(
      `${pluginId}: ${merged.status} (${record.mode}, ${merged.findings.length} finding(s))`,
    )
  }

  writeAuditsIndex(outDir, summariesById)
  return { updatedPlugins, failedPlugins }
}

const writeOutputs = (outputs) => {
  if (!process.env.GITHUB_OUTPUT) return
  appendFileSync(
    process.env.GITHUB_OUTPUT,
    Object.entries(outputs)
      .map(([key, value]) => `${key}=${value}\n`)
      .join(''),
  )
}

const USAGE = 'usage: publish.mjs --work <dir> --reviews <dir> --out <dir> [--audits <audits.json>]'

const main = () => {
  const args = process.argv.slice(2)
  const workDir = readOption(args, '--work')
  const reviewsDir = readOption(args, '--reviews')
  const outDir = readOption(args, '--out')
  if (!workDir || !reviewsDir || !outDir) throw new Error(USAGE)
  const auditsPath = readOption(args, '--audits')
  const { updatedPlugins, failedPlugins } = publishAudits({
    preparedDir: join(workDir, 'prepared'),
    reviewsDir,
    outDir,
    existingAudits: auditsPath && existsSync(auditsPath) ? readJson(auditsPath) : { plugins: {} },
  })
  writeOutputs({
    updated: updatedPlugins.length > 0,
    count: updatedPlugins.length,
    plugins: updatedPlugins.join(','),
  })
  if (failedPlugins.length > 0) {
    console.error(`Audit failed for: ${failedPlugins.join(', ')}`)
    process.exitCode = 1
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    main()
  } catch (error) {
    console.error(error.message)
    process.exit(1)
  }
}
