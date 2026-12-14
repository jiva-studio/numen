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
    ['numen-macos-universal/Numen-' + version + '.dmg']: 'an invented mac image of ' + version,
    ['numen-linux-amd64/numen_' + version + '_linux_amd64.tar.gz']: 'an invented linux archive of ' + version,
    ['numen-linux-amd64-snap/numen_' + version + '_linux_amd64.snap']: 'an invented amd64 snap of ' + version,
    ['numen-linux-arm64-snap/numen_' + version + '_linux_arm64.snap']: 'an invented arm64 snap of ' + version,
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
    'numen-linux-amd64.snap': builds['numen-linux-amd64-snap/numen_' + version + '_linux_amd64.snap'],
    'numen-linux-arm64.snap': builds['numen-linux-arm64-snap/numen_' + version + '_linux_arm64.snap'],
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
    'numen-' + stamp + '-linux-amd64.snap',
    'numen-' + stamp + '-linux-amd64.tar.gz',
    'numen-' + stamp + '-linux-arm64.snap',
    'numen-' + stamp + '-macos.dmg',
    'numen-linux-amd64.snap',
    'numen-linux-amd64.tar.gz',
    'numen-linux-arm64.snap',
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
test('only the feed job talks to Bunny', () => {
  const { jobs } = readWorkflow('release')
  assert.ok(jobs.feed, 'the workflow has no job feed')
  assert.ok(jobs.stage, 'the workflow has no job stage')
  assert.equal(jobs.stage.environment, undefined)
  for (const [name, job] of Object.entries(jobs)) {
    if (name !== 'feed') assert.doesNotMatch(JSON.stringify(job), BUNNY, 'job ' + name + ' talks to Bunny')
  }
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

const UNSIGNED_EXECUTABLE_MEMORY = /<key>com\.apple\.security\.cs\.allow-unsigned-executable-memory<\/key>\s*<true\/>/u

function writeGoModule(directory, files) {
  mkdirSync(directory, { recursive: true })
  for (const [name, content] of Object.entries(files)) writeFileSync(join(directory, name), content)
}

function buildPluginBinary(runnerTemp, name, importsWazero) {
  const source = join(runnerTemp, 'source', name)
  const wazero = join(runnerTemp, 'source', 'wazero')
  writeGoModule(wazero, {
    'go.mod': 'module github.com/tetratelabs/wazero\n\ngo 1.22\n',
    'wazero.go': 'package wazero\n\nfunc NewRuntimeConfig() int { return 1 }\n',
  })
  const requirement = 'require github.com/tetratelabs/wazero v1.12.0\n\nreplace github.com/tetratelabs/wazero => ../wazero\n'
  writeGoModule(source, {
    'go.mod': 'module example.test/' + name + '\n\ngo 1.22\n\n' + (importsWazero ? requirement : ''),
    'main.go': importsWazero
      ? 'package main\n\nimport "github.com/tetratelabs/wazero"\n\nfunc main() { println(wazero.NewRuntimeConfig()) }\n'
      : 'package main\n\nfunc main() { println(1) }\n',
  })
  const binary = join(runnerTemp, 'Numen.app', 'Contents', 'Resources', 'plugins', name, 'bin', name)
  const build = spawnSync('go', ['build', '-o', binary, '.'], {
    cwd: source,
    encoding: 'utf8',
    env: { ...process.env, GOWORK: 'off', GOFLAGS: '-mod=mod', GOPROXY: 'off', GOTOOLCHAIN: 'local' },
  })
  assert.equal(build.status, 0, 'go build of ' + name + ' failed:\n' + build.stderr)
  return binary
}

function writeFakeCodesign(runnerTemp) {
  const tools = join(runnerTemp, 'tools')
  const log = join(runnerTemp, 'codesign.log')
  mkdirSync(tools, { recursive: true })
  const script = '#!/usr/bin/env node\nrequire("node:fs").appendFileSync(' + JSON.stringify(log) + ', JSON.stringify(process.argv.slice(2)) + "\\n")\n'
  writeFileSync(join(tools, 'codesign'), script, { mode: 0o755 })
  return { tools, log }
}

function readEntitlements(log, target) {
  const calls = readFileSync(log, 'utf8').trim().split('\n').map((line) => JSON.parse(line))
  const signing = calls.find((args) => args.at(-1) === target && args.includes('--entitlements'))
  assert.ok(signing, target + ' was not signed with entitlements')
  return readFileSync(join(ROOT, signing[signing.indexOf('--entitlements') + 1]), 'utf8')
}

// Guards the rule that a plugin that compiles WebAssembly to machine code may run unsigned code pages under the
// hardened runtime, and that no other binary of the bundle may.
test('the macOS bundle lets only the plugins that link wazero run unsigned executable memory', (context) => {
  const runnerTemp = createRunnerTemp(context)
  const pdf = buildPluginBinary(runnerTemp, 'readers-pdf', true)
  const epub = buildPluginBinary(runnerTemp, 'readers-epub', false)
  mkdirSync(join(runnerTemp, 'Numen Flashcards.app'), { recursive: true })
  const { tools, log } = writeFakeCodesign(runnerTemp)
  const step = getStep(readWorkflow('release'), 'macos', 'Sign application bundle')

  const run = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step.run], {
    cwd: ROOT,
    encoding: 'utf8',
    env: { PATH: tools + ':' + process.env.PATH, HOME: runnerTemp, RUNNER_TEMP: runnerTemp, KEYCHAIN: 'signing.keychain-db', IDENTITY: 'ABC123' },
  })
  assert.equal(run.status, 0, step.name + ' failed:\n' + run.stdout + run.stderr)

  assert.match(readEntitlements(log, pdf), UNSIGNED_EXECUTABLE_MEMORY)
  assert.doesNotMatch(readEntitlements(log, epub), UNSIGNED_EXECUTABLE_MEMORY)
  assert.doesNotMatch(readEntitlements(log, join(runnerTemp, 'Numen.app')), UNSIGNED_EXECUTABLE_MEMORY)
})

function buildWindowsBinary(runnerTemp, name, ldflags) {
  const source = join(runnerTemp, 'source', name)
  writeGoModule(source, {
    'go.mod': 'module example.test/' + name + '\n\ngo 1.22\n',
    'main.go': 'package main\n\nfunc main() { println(1) }\n',
  })
  const binary = join(runnerTemp, name + '.exe')
  const build = spawnSync('go', ['build', '-buildvcs=false', '-ldflags', ldflags, '-o', binary, '.'], {
    cwd: source,
    encoding: 'utf8',
    env: { ...process.env, GOOS: 'windows', GOARCH: 'amd64', GOWORK: 'off', GOPROXY: 'off', GOTOOLCHAIN: 'local' },
  })
  assert.equal(build.status, 0, 'go build of ' + name + ' failed:\n' + build.stderr)
  return binary
}

function checkWindowsGui(binary) {
  return spawnSync('bash', [join(ROOT, '.github/scripts/check-windows-gui.sh'), binary], { encoding: 'utf8' })
}

// Guards the check the Windows build runs on numen.exe and numen-flashcards.exe: a console program
// opens a console window beside the app.
test('the Windows build accepts a window program and refuses a console program', (context) => {
  const runnerTemp = createRunnerTemp(context)

  const windowProgram = checkWindowsGui(buildWindowsBinary(runnerTemp, 'window', '-H windowsgui -s -w'))
  assert.equal(windowProgram.status, 0, 'the check refused a window program:\n' + windowProgram.stderr)

  const consoleProgram = checkWindowsGui(buildWindowsBinary(runnerTemp, 'console', '-s -w'))
  assert.notEqual(consoleProgram.status, 0, 'the check accepted a console program')
  assert.match(consoleProgram.stderr, /subsystem 3/u)
})
