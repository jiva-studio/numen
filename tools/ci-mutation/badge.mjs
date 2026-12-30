#!/usr/bin/env node
/**
 * Updates the mutation score badge endpoint in branch `badges`.
 *
 * Reads all mutation reports in .mutation/reports, sums detected and
 * undetected mutants across all targets, calculates overall efficacy,
 * and updates mutation.json in the `badges` branch via GitHub API.
 */
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { root, OUTPUT } from './targets.mjs'
import { updateBadgeBranch } from '../shared/badge.mjs'
import { getScore } from './report.mjs'

export const calculateMutationScore = (reportsDir = join(root, OUTPUT, 'reports')) => {
  if (!existsSync(reportsDir)) return null
  const files = readdirSync(reportsDir, { recursive: true }).filter((f) => f.endsWith('.json'))
  if (files.length === 0) return null

  const counts = {}

  for (const file of files) {
    try {
      const data = JSON.parse(readFileSync(join(reportsDir, file), 'utf8'))
      for (const f of Object.values(data.files ?? {})) {
        for (const m of f.mutants ?? []) {
          counts[m.status] = (counts[m.status] ?? 0) + 1
        }
      }
    } catch {
      // Ignore unparseable shard reports
    }
  }

  const { detected, undetected, total, efficacy } = getScore(counts)
  if (total === 0) return null
  const round = counts.Timeout ? Math.floor : Math.round
  return { detected, undetected, total, efficacy: efficacy === null ? null : round(efficacy) }
}

const main = async () => {
  const result = calculateMutationScore()
  if (!result) {
    console.log('[mutation-badge] No mutation reports found; skipping badge update.')
    return
  }

  const { efficacy, detected, undetected, total } = result
  const timeouts = total - detected - undetected
  const color =
    efficacy === null ? 'lightgrey' : efficacy >= 85 ? 'brightgreen' : efficacy >= 70 ? 'yellow' : 'red'
  const message = efficacy === null ? 'not measured' : `${timeouts ? '≥' : ''}${efficacy}%`
  const payload = {
    schemaVersion: 1,
    label: 'mutation score',
    message,
    color,
  }

  console.log(
    `[mutation-badge] Total efficacy: ${message} (${detected}/${total} detected, ${timeouts} timed out)`,
  )
  await updateBadgeBranch('mutation.json', payload)
}

if (process.argv[1] && process.argv[1].endsWith('badge.mjs')) {
  main().catch((err) => {
    console.error(err)
    process.exit(1)
  })
}
