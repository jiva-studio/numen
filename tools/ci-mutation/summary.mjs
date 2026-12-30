#!/usr/bin/env node
/**
 * The survivors of one shard's report in Markdown, for the job summary.
 *
 *   node summary.mjs <target> <shard name>
 */
import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { formatSurvivors } from './mutate.mjs'
import { formatEfficacy, readMutants, summarize } from './report.mjs'
import { OUTPUT, getTarget, root } from './targets.mjs'

/** The most survivors the summary lists; the rest are in the shard's report artifact. */
const LISTED = 1000

/** The summary of one shard, or of its missing report when `mutants` is null. */
export const renderSummary = (name, mutants) => {
  if (mutants === null) return `### ${name}\n\nNo report: the shard did not finish.\n`
  const summary = summarize(mutants)
  const { counts, total } = summary
  const lines = formatSurvivors(mutants)
  const counted = [
    `${total} mutants`,
    `${counts.Killed ?? 0} killed`,
    `${counts.Survived ?? 0} survived`,
    `${counts.Timeout ?? 0} timed out`,
    `${counts.NoCoverage ?? 0} not covered`,
    `efficacy ${formatEfficacy(summary)}`,
  ].join(', ')
  const listed =
    lines.length > 0 ? `\n\`\`\`text\n${lines.slice(0, LISTED).join('\n')}\n\`\`\`\n` : ''
  const rest =
    lines.length > LISTED
      ? `\n${lines.length - LISTED} more in the artifact \`mutation-${name}\`.\n`
      : ''
  return `### ${name}\n\n${counted}.\n${listed}${rest}`
}

if (process.argv[1] === new URL(import.meta.url).pathname) {
  const [targetName, name] = process.argv.slice(2)
  const target = getTarget(targetName)
  const path = join(root, OUTPUT, 'reports', `${name}.json`)
  const mutants = existsSync(path)
    ? readMutants(target, [JSON.parse(readFileSync(path, 'utf8'))])
    : null
  process.stdout.write(renderSummary(name, mutants))
}
