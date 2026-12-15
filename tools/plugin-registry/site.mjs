#!/usr/bin/env node
/**
 * Whether the published site is older than the published registry: no run of the Site workflow
 * on main has succeeded since a registry run on main last published the registry, or, when none of
 * the recent registry runs published it, since it was collected. A Site run that starts while the
 * registry is collected reads the old one, so the time of the upload is the one compared. The
 * registry workflow then starts the site again, which a failed rebuild would otherwise leave undone
 * until the registry changes.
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

/** The workflow that publishes the registry, and its step that uploads it. */
export const REGISTRY_WORKFLOW = 'plugin-registry.yml'
export const PUBLISH_STEP = 'Publish the registry'

/** How many of the newest registry runs are searched for the last upload. */
const RUNS_SEARCHED = 20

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
 * When the newest of the recent registry runs on main finished uploading the registry, or null
 * when none of them uploaded it.
 *
 * @param {string} repo - owner/name
 * @param {ReturnType<typeof createGitHub>} github
 * @returns {Promise<string | null>}
 */
export const getLastPublication = async (repo, github) => {
  const runs = await github.getJson(
    `/repos/${repo}/actions/workflows/${REGISTRY_WORKFLOW}/runs?branch=main&per_page=${RUNS_SEARCHED}`,
  )
  if (runs.status !== 200)
    throw new Error(`GitHub answered the runs of ${REGISTRY_WORKFLOW} with ${runs.status}`)
  for (const run of runs.body.workflow_runs ?? []) {
    const jobs = await github.getJson(`/repos/${repo}/actions/runs/${run.id}/jobs`)
    if (jobs.status !== 200)
      throw new Error(`GitHub answered the jobs of run ${run.id} with ${jobs.status}`)
    const step = (jobs.body.jobs ?? [])
      .flatMap((job) => job.steps ?? [])
      .find((one) => one.name === PUBLISH_STEP && one.conclusion === 'success')
    if (step) return step.completed_at
  }
  return null
}

/**
 * Whether a site whose newest successful build started at `siteStartedAt` predates a registry
 * published at `publishedAt`.
 *
 * @param {string} publishedAt
 * @param {string | null} siteStartedAt
 */
export const isSiteBehind = (publishedAt, siteStartedAt) =>
  siteStartedAt === null || Date.parse(siteStartedAt) < Date.parse(publishedAt)

const main = async () => {
  const [file] = process.argv.slice(2)
  if (!file) throw new Error('usage: site.mjs <latest.json>')
  let isBehind = false
  if (existsSync(file)) {
    const { generatedAt } = JSON.parse(readFileSync(file, 'utf8'))
    const repo = process.env.GITHUB_REPOSITORY
    if (!repo) throw new Error('GITHUB_REPOSITORY is not set')
    const github = createGitHub({ token: process.env.GITHUB_TOKEN || process.env.GH_TOKEN })
    const publishedAt = (await getLastPublication(repo, github)) ?? generatedAt
    const siteStartedAt = await getLastSiteStart(repo, github)
    isBehind = isSiteBehind(publishedAt, siteStartedAt)
    console.log(`registry published ${publishedAt}, site built ${siteStartedAt ?? 'never'}`)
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
