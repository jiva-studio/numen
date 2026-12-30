// The workflow of the App Store listing: what starts it, what it checks first and what the lane may change.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { describe, it } from 'node:test'
import { load } from 'js-yaml'

const WORKFLOWS = new URL('../workflows/', import.meta.url)
const FILE = 'notes-ios-app-store-listing.yml'
const SECRETS = [
  'APPLE_STORE_CONNECT_API_KEY',
  'APPLE_STORE_CONNECT_API_KEY_ID',
  'APPLE_STORE_CONNECT_API_KEY_ISSUER',
]

const workflow = load(readFileSync(new URL(FILE, WORKFLOWS), 'utf8'))
const { steps } = workflow.jobs.listing
const upload = steps.at(-1)
const fastfile = readFileSync(
  new URL('../../apps/mobile/notes/fastlane/Fastfile', import.meta.url),
  'utf8',
)
const ios = fastfile.slice(fastfile.indexOf('platform :ios do'))
const lane = ios.slice(ios.indexOf('lane :listing do')).split('\n  end\n')[0]

describe('the workflow of the App Store listing', () => {
  it('starts only by hand', () => {
    assert.deepEqual(Object.keys(workflow.on), ['workflow_dispatch'])
    for (const file of readdirSync(WORKFLOWS)) {
      assert.ok(
        !readFileSync(new URL(file, WORKFLOWS), 'utf8').includes(`./.github/workflows/${FILE}`),
        file,
      )
    }
  })

  it('only checks the listing unless it is told to send it', () => {
    const input = workflow.on.workflow_dispatch.inputs.validate_only
    assert.equal(input.type, 'boolean')
    assert.equal(input.default, true)
    assert.equal(upload.env.VALIDATE_ONLY, '${{ inputs.validate_only }}')
    assert.match(upload.run, /fastlane ios listing "validate_only:\$VALIDATE_ONLY"$/)
  })

  it('checks the texts and the pictures before the secrets are read', () => {
    const check = steps.findIndex(({ run }) => run === 'node tools/store-shots/checkListing.mjs')
    const holder = steps.findIndex((step) => JSON.stringify(step).includes('secrets.'))
    assert.ok(check >= 0 && check < holder)
  })

  it('gives the key of App Store Connect to the upload alone', () => {
    const { steps: all, ...job } = workflow.jobs.listing
    assert.ok(!JSON.stringify([workflow.env ?? null, job, all.slice(0, -1)]).includes('secrets.'))
    for (const name of SECRETS) assert.equal(upload.env[name], `\${{ secrets.${name} }}`)
  })
})

describe('the lane of the App Store listing', () => {
  it('ends before the upload when it only checks', () => {
    const end = lane.search(/next if options\[:validate_only\]\.to_s != "false"/)
    assert.ok(end >= 0 && end < lane.indexOf('upload_to_app_store('))
  })

  it('sends no build, no version, no review and no price', () => {
    for (const option of [
      /skip_binary_upload: true/,
      /skip_app_version_update: true/,
      /submit_for_review: false/,
    ])
      assert.match(lane, option)
    assert.doesNotMatch(
      lane,
      /ipa:|automatic_release|auto_release_date|phased_release: true|reject_if_possible|price|availability|category|app_rating|in_app_purchase/,
    )
  })
})
