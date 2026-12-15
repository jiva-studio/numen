#!/usr/bin/env node
/**
 * Whether the published site is older than the published registry: no run of the Site workflow
 * on main has succeeded since the registry was collected. The registry workflow then starts the
 * site again, which a failed rebuild would otherwise leave undone until the registry changes.
 *
 *   node site.mjs <latest.json>
 *
 * Prints `behind=true` or `behind=false`, also to GITHUB_OUTPUT when set; an absent registry file
 * is not behind. Environment: GITHUB_REPOSITORY, and GITHUB_TOKEN or GH_TOKEN.
 */
import { appendFileSync, existsSync, readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { createGitHub } from './github.mjs'

/** The workflow that builds and deploys the site. */
export const SITE_WORKFLOW = 'site.yml'

/**
 * When the newest successful run of the Site workflow on main started, or null when none has
 * succeeded.
 *
 * @param {string} repo - owner/name
 * @param {ReturnType<typeof createGitHub>} github
 * @returns {Promise<string | null>}
 */
export const getLastSiteStart = async (repo, github) => {
  const runs = await github.getJson(
    `/repos/${repo}/actions/workflows/${SITE_WORKFLOW}/runs?branch=main&status=success&per_page=1`,
  )
  if (runs.status !== 200)
    throw new Error(`GitHub answered the runs of ${SITE_WORKFLOW} with ${runs.status}`)
  return runs.body.workflow_runs?.[0]?.run_started_at ?? null
}

/**
 * Whether a site whose newest successful build started at `siteStartedAt` predates a registry
 * collected at `generatedAt`.
 *
 * @param {string} generatedAt
 * @param {string | null} siteStartedAt
 */
export const isSiteBehind = (generatedAt, siteStartedAt) =>
  siteStartedAt === null || Date.parse(siteStartedAt) < Date.parse(generatedAt)

const main = async () => {
  const [file] = process.argv.slice(2)
  if (!file) throw new Error('usage: site.mjs <latest.json>')
  let isBehind = false
  if (existsSync(file)) {
    const { generatedAt } = JSON.parse(readFileSync(file, 'utf8'))
    const repo = process.env.GITHUB_REPOSITORY
    if (!repo) throw new Error('GITHUB_REPOSITORY is not set')
    const github = createGitHub({ token: process.env.GITHUB_TOKEN || process.env.GH_TOKEN })
    const siteStartedAt = await getLastSiteStart(repo, github)
    isBehind = isSiteBehind(generatedAt, siteStartedAt)
    console.log(`registry collected ${generatedAt}, site built ${siteStartedAt ?? 'never'}`)
  }
  console.log(`behind=${isBehind}`)
  if (process.env.GITHUB_OUTPUT) appendFileSync(process.env.GITHUB_OUTPUT, `behind=${isBehind}\n`)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main().catch((error) => {
    console.error(error.message)
    process.exit(1)
  })
}
