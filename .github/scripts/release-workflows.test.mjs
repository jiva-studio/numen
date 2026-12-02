// The release and nightly workflows over invented builds: the steps that stage a release and
// write its feed run as bash in a folder of their own, and the jobs that cannot run here are
// read from the workflow.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { load } from 'js-yaml'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))
const RELEASES = 'https://github.com/jiva-studio/numen/releases'
const BUNNY = /BUNNY_|SERVED_FROM|api\.bunny\.net/u

const RELEASE_RUNS = {
  stable: { version: '2026.12.0', build: '2412', commit: '4f2c9e1', shelf: 'latest' },
  nightly: { version: '2026.12.1-nightly.2430', build: '2430', commit: 'b7d03a5', shelf: 'nightly' },
}

function readWorkflow(name) {
  return load(readFileSync(new URL('../workflows/' + name + '.yml', import.meta.url), 'utf8'))
}

function getStep(workflow, job, name) {
  const steps = workflow.jobs[job]?.steps
  assert.ok(steps, 'the workflow has no job ' + job)
  const step = steps.find((one) => one.name === name)
  assert.ok(step?.run, 'job ' + job + ' has no step "' + name + '"')
  return step
}

function getStamp(channel) {
  const { version, build, commit } = RELEASE_RUNS[channel]
  return version + '-' + build + '-' + commit
}

function createContext(channel) {
  const { version, build, commit, shelf } = RELEASE_RUNS[channel]
  return {
    'needs.naming.outputs.version': version,
    'needs.naming.outputs.build': build,
    'needs.naming.outputs.commit': commit,
    'needs.naming.outputs.stamp': getStamp(channel),
    'needs.naming.outputs.channel': channel,
    'needs.naming.outputs.shelf': shelf,
    'github.server_url': 'https://github.com',
    'github.repository': 'jiva-studio/numen',
    'vars.BUNNY_SERVED_FROM': 'https://downloads.example.test',
  }
}

function resolveEnv(env, context) {
  return Object.fromEntries(
    Object.entries(env ?? {}).map(([name, value]) => [
      name,
      String(value).replace(/\$\{\{\s*(.+?)\s*\}\}/gu, (_, expression) => {
        assert.ok(expression in context, 'the test gives no value for ${{ ' + expression + ' }}')
        return context[expression]
      }),
    ]),
  )
}

function runStep(step, { runnerTemp, context }) {
  const run = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step.run], {
    cwd: ROOT,
    encoding: 'utf8',
    env: { PATH: process.env.PATH, HOME: runnerTemp, RUNNER_TEMP: runnerTemp, ...resolveEnv(step.env, context) },
  })
  assert.equal(run.status, 0, step.name + ' failed:\n' + run.stdout + run.stderr)
}

function createRunnerTemp(context) {
  const directory = mkdtempSync(join(tmpdir(), 'numen-release-'))
  context.after(() => rmSync(directory, { recursive: true, force: true }))
  return directory
}

function writeBuilds(runnerTemp, version) {
  const built = join(runnerTemp, 'built')
  const builds = {
    'numen-macos-universal/Numen-' + version + '.dmg': 'an invented mac image of ' + version,
    'numen-linux-amd64/numen_' + version + '_linux_amd64.tar.gz': 'an invented linux archive of ' + version,
    'numen-linux-recipes/PKGBUILD': 'pkgname=numen-bin\n',
    'numen-linux-recipes/numen-nix.tar.gz': 'an invented nix flake of ' + version,
  }
  for (const [path, content] of Object.entries(builds)) {
    mkdirSync(join(built, path, '..'), { recursive: true })
    writeFileSync(join(built, path), content)
  }
  writeFileSync(join(runnerTemp, 'notes.md'), '## What is new\n\nInvented notes.\n')
  return {
    'numen-macos.dmg': builds['numen-macos-universal/Numen-' + version + '.dmg'],
    'numen-linux-amd64.tar.gz': builds['numen-linux-amd64/numen_' + version + '_linux_amd64.tar.gz'],
  }
}

function stageRelease(channel, runnerTemp) {
  const workflow = readWorkflow('release')
  const context = createContext(channel)
  const builds = writeBuilds(runnerTemp, RELEASE_RUNS[channel].version)
  runStep(getStep(workflow, 'stage', 'Stage release files'), { runnerTemp, context })
  runStep(getStep(workflow, 'stage', 'Generate SHA256 checksums'), { runnerTemp, context })
  return builds
}

function readSha256(path) {
  return createHash('sha256').update(readFileSync(path)).digest('hex')
}

function buildRecipes(channel, runnerTemp) {
  const workflow = readWorkflow('release')
  const context = createContext(channel)
  const { version } = RELEASE_RUNS[channel]
  writeFileSync(join(runnerTemp, 'numen_' + version + '_linux_amd64.tar.gz'), 'an invented linux archive of ' + version)
  runStep(getStep(workflow, 'linux', 'Build Arch package'), { runnerTemp, context })
  runStep(getStep(workflow, 'linux', 'Build Nix flake'), { runnerTemp, context })
}

function readNixRelease(runnerTemp) {
  const read = spawnSync('tar', ['-xzOf', join(runnerTemp, 'numen-nix.tar.gz'), './tools/build-nix/release.json'], {
    encoding: 'utf8',
  })
  assert.equal(read.status, 0, read.stderr)
  return JSON.parse(read.stdout)
}

function getStoragePaths(run) {
  const paths = [...run.matchAll(/\$\{?(?:ZONE|SERVED_FROM)\}?\/([^\s"'|)]+)/gu)].map((match) => match[1])
  return paths.map((path) => {
    const variable = /^\$\{?(\w+)\}?$/u.exec(path)?.[1]
    if (variable === undefined) return path
    return new RegExp('\\b' + variable + '="?([^"\\s]+)"?').exec(run)?.[1] ?? path
  })
}

for (const channel of Object.keys(RELEASE_RUNS)) {
  const name = 'the ' + channel + ' feed sends each download link to the stamped file on the GitHub release of its version'
  test(name, (context) => {
    const runnerTemp = createRunnerTemp(context)
    const builds = stageRelease(channel, runnerTemp)
    const { version } = RELEASE_RUNS[channel]
    const stamp = getStamp(channel)
    const upload = join(runnerTemp, 'upload')
    const text = readFileSync(join(upload, 'latest.json'), 'utf8')
    const feed = JSON.parse(text)

    assert.doesNotMatch(text, /dl\.numen\.md|downloads\.example\.test|releases\/latest\//u)
    const fields = ['version', 'build', 'commit', 'stamp', 'channel', 'notes', 'released', 'files']
    assert.deepEqual(Object.keys(feed), fields)
    assert.equal(feed.version, version)
    assert.equal(feed.stamp, stamp)
    assert.equal(feed.notes, RELEASES + '/tag/v' + version)
    assert.deepEqual(
      feed.files.map((file) => [file.name, file.url]),
      Object.keys(builds).map((name) => [
        name,
        RELEASES + '/download/v' + version + '/' + name.replace('numen-', 'numen-' + stamp + '-'),
      ]),
    )
    for (const file of feed.files) {
      assert.equal(file.size, Buffer.byteLength(builds[file.name]))
      assert.equal(file.sha256, createHash('sha256').update(builds[file.name]).digest('hex'))
    }
  })
}

test('the staged release holds each build under its plain and its stamped name and no folders', (context) => {
  const runnerTemp = createRunnerTemp(context)
  const builds = stageRelease('nightly', runnerTemp)
  const stamp = getStamp('nightly')
  const upload = join(runnerTemp, 'upload')
  const staged = readdirSync(upload).sort()

  assert.deepEqual(staged, [
    'PKGBUILD',
    'checksums.txt',
    'latest.json',
    'numen-' + stamp + '-linux-amd64.tar.gz',
    'numen-' + stamp + '-macos.dmg',
    'numen-linux-amd64.tar.gz',
    'numen-macos.dmg',
    'numen-nix.tar.gz',
  ])
  for (const name of staged) assert.ok(statSync(join(upload, name)).isFile(), name + ' is not a file')
  for (const [name, content] of Object.entries(builds)) {
    const stamped = name.replace('numen-', 'numen-' + stamp + '-')
    assert.equal(readFileSync(join(upload, name), 'utf8'), content)
    assert.equal(readSha256(join(upload, stamped)), readSha256(join(upload, name)))
  }
})

for (const channel of Object.keys(RELEASE_RUNS)) {
  const name = 'the Arch and Nix recipes of a ' + channel + ' release name the archive on the GitHub release of the version'
  test(name, (context) => {
    const runnerTemp = createRunnerTemp(context)
    buildRecipes(channel, runnerTemp)
    const { version } = RELEASE_RUNS[channel]
    const archive = RELEASES + '/download/v' + version + '/numen-' + getStamp(channel) + '-linux-amd64.tar.gz'

    const recipe = readFileSync(join(runnerTemp, 'arch', 'PKGBUILD'), 'utf8')
    assert.equal(/^source=\(".*?::(.+)"\)$/mu.exec(recipe)?.[1], archive)
    const srcinfo = readFileSync(join(runnerTemp, 'arch', '.SRCINFO'), 'utf8')
    assert.equal(/^\tsource = .*?::(.+)$/mu.exec(srcinfo)?.[1], archive)
    assert.equal(readNixRelease(runnerTemp).url, archive)
  })
}

// Guards the rule that the build files live on GitHub only and the download host keeps the feeds.
test('only the feed job talks to Bunny and it writes the feed alone', () => {
  const { jobs } = readWorkflow('release')
  assert.ok(jobs.feed, 'the workflow has no job feed')
  assert.ok(jobs.stage, 'the workflow has no job stage')
  assert.equal(jobs.stage.environment, undefined)
  for (const [name, job] of Object.entries(jobs)) {
    if (name !== 'feed') assert.doesNotMatch(JSON.stringify(job), BUNNY, 'job ' + name + ' talks to Bunny')
  }
  const runs = jobs.feed.steps.map((step) => step.run ?? '').join('\n')
  const paths = getStoragePaths(runs)
  assert.ok(paths.length > 0, 'the feed job names no address on the download host')
  for (const path of paths) assert.equal(path, '$SHELF/latest.json')
})

// Guards the rule that a feed never names a file that is not yet on GitHub.
test('the feed is written only after the GitHub release exists', () => {
  const { jobs } = readWorkflow('release')
  assert.ok(jobs.feed, 'the workflow has no job feed')
  assert.ok(jobs.feed.needs.includes('announce'))
  assert.match(jobs.feed.if, /needs\.announce\.result == 'success'/u)
})

// Guards the rule that pruning touches GitHub only and the nightly holds no download host secret.
test('the nightly prunes old builds on GitHub only', () => {
  const { jobs } = readWorkflow('nightly')
  assert.equal(jobs['prune-cdn'], undefined)
  assert.ok(!jobs.notify.needs.includes('prune-cdn'))
  for (const [name, job] of Object.entries(jobs)) {
    assert.equal(job.environment, undefined, 'job ' + name + ' takes the production environment')
    assert.doesNotMatch(JSON.stringify(job), /BUNNY_/u, 'job ' + name + ' talks to Bunny')
  }
})
