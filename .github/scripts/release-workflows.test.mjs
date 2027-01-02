// The release and nightly workflows over invented builds: the steps that stage a release and
// write its feed run as bash in a folder of their own, and the jobs that cannot run here are
// read from the workflow.
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import {
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { load } from 'js-yaml'

const ROOT = fileURLToPath(new URL('../../', import.meta.url))
const RELEASES = 'https://github.com/jiva-studio/numen/releases'
const DOWNLOADS = 'https://dl.numen.md'
const BUNNY = /BUNNY_|SERVED_FROM|api\.bunny\.net/u

const RELEASE_RUNS = {
  stable: { version: '2026.12.0', build: '2412', commit: '4f2c9e1', shelf: 'latest' },
  nightly: {
    version: '2026.12.1-nightly.2430',
    build: '2430',
    commit: 'b7d03a5',
    shelf: 'nightly',
  },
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

function getLabel(channel) {
  return channel === 'stable' ? RELEASE_RUNS[channel].version : getStamp(channel)
}

function createContext(channel) {
  const { version, build, commit, shelf } = RELEASE_RUNS[channel]
  return {
    'needs.naming.outputs.version': version,
    'needs.naming.outputs.build': build,
    'needs.naming.outputs.commit': commit,
    'needs.naming.outputs.stamp': getStamp(channel),
    'needs.naming.outputs.label': getLabel(channel),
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
    env: {
      PATH: process.env.PATH,
      HOME: runnerTemp,
      RUNNER_TEMP: runnerTemp,
      ...readWorkflow('release').env,
      ...resolveEnv(step.env, context),
    },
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
    ['numen-linux-amd64/numen_' + version + '_linux_amd64.tar.gz']:
      'an invented linux archive of ' + version,
    ['numen-linux-amd64/numen_' + version + '_linux_amd64.deb']:
      'an invented amd64 deb of ' + version,
    ['numen-linux-arm64/numen_' + version + '_linux_arm64.deb']:
      'an invented arm64 deb of ' + version,
    ['numen-linux-amd64/numen_' + version + '_linux_amd64.rpm']:
      'an invented amd64 rpm of ' + version,
    ['numen-linux-arm64/numen_' + version + '_linux_arm64.rpm']:
      'an invented arm64 rpm of ' + version,
    ['numen-linux-amd64-flatpak/numen_' + version + '_linux_amd64.flatpak']:
      'an invented amd64 flatpak of ' + version,
    ['numen-linux-arm64-flatpak/numen_' + version + '_linux_arm64.flatpak']:
      'an invented arm64 flatpak of ' + version,
    ['numen-linux-amd64-snap/numen_' + version + '_linux_amd64.snap']:
      'an invented amd64 snap of ' + version,
    ['numen-linux-arm64-snap/numen_' + version + '_linux_arm64.snap']:
      'an invented arm64 snap of ' + version,
    ['numen-linux-amd64-appimage/numen_' + version + '_linux_amd64.AppImage']:
      'an invented amd64 AppImage of ' + version,
    ['numen-linux-arm64-appimage/numen_' + version + '_linux_arm64.AppImage']:
      'an invented arm64 AppImage of ' + version,
    ['numen-linux-amd64-appimage/numen_' + version + '_linux_amd64.AppImage.zsync']:
      'an invented amd64 zsync of ' + version,
    ['numen-linux-arm64-appimage/numen_' + version + '_linux_arm64.AppImage.zsync']:
      'an invented arm64 zsync of ' + version,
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
    'numen-linux-amd64.tar.gz':
      builds['numen-linux-amd64/numen_' + version + '_linux_amd64.tar.gz'],
    'numen-linux-amd64.deb':
      builds['numen-linux-amd64/numen_' + version + '_linux_amd64.deb'],
    'numen-linux-arm64.deb':
      builds['numen-linux-arm64/numen_' + version + '_linux_arm64.deb'],
    'numen-linux-amd64.rpm':
      builds['numen-linux-amd64/numen_' + version + '_linux_amd64.rpm'],
    'numen-linux-arm64.rpm':
      builds['numen-linux-arm64/numen_' + version + '_linux_arm64.rpm'],
    'numen-linux-amd64.flatpak':
      builds['numen-linux-amd64-flatpak/numen_' + version + '_linux_amd64.flatpak'],
    'numen-linux-arm64.flatpak':
      builds['numen-linux-arm64-flatpak/numen_' + version + '_linux_arm64.flatpak'],
    'numen-linux-amd64.snap':
      builds['numen-linux-amd64-snap/numen_' + version + '_linux_amd64.snap'],
    'numen-linux-arm64.snap':
      builds['numen-linux-arm64-snap/numen_' + version + '_linux_arm64.snap'],
    'numen-linux-amd64.AppImage':
      builds['numen-linux-amd64-appimage/numen_' + version + '_linux_amd64.AppImage'],
    'numen-linux-arm64.AppImage':
      builds['numen-linux-arm64-appimage/numen_' + version + '_linux_arm64.AppImage'],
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
  writeFileSync(
    join(runnerTemp, 'numen_' + version + '_linux_amd64.tar.gz'),
    'an invented linux archive of ' + version,
  )
  runStep(getStep(workflow, 'linux', 'Build Arch package'), { runnerTemp, context })
  runStep(getStep(workflow, 'linux', 'Build Nix flake'), { runnerTemp, context })
}

function readNixRelease(runnerTemp) {
  const read = spawnSync(
    'tar',
    ['-xzOf', join(runnerTemp, 'numen-nix.tar.gz'), './tools/build-nix/release.json'],
    {
      encoding: 'utf8',
    },
  )
  assert.equal(read.status, 0, read.stderr)
  return JSON.parse(read.stdout)
}

function getLabelled(channel, name) {
  return name.replace('numen-', 'numen-' + getLabel(channel) + '-')
}

function getSha256Line(content, name) {
  return createHash('sha256').update(content).digest('hex') + '  ' + name
}

for (const channel of Object.keys(RELEASE_RUNS)) {
  const name =
    'the ' +
    channel +
    ' feed sends each download link to the labelled file in the folder of its version on dl.numen.md'
  test(name, (context) => {
    const runnerTemp = createRunnerTemp(context)
    const builds = stageRelease(channel, runnerTemp)
    const { version } = RELEASE_RUNS[channel]
    const text = readFileSync(join(runnerTemp, 'upload', 'shelf', 'latest.json'), 'utf8')
    const feed = JSON.parse(text)

    assert.doesNotMatch(text, /github\.com\/jiva-studio\/numen\/releases\/download/u)
    const fields = ['version', 'build', 'commit', 'stamp', 'channel', 'notes', 'released', 'files']
    assert.deepEqual(Object.keys(feed), fields)
    assert.equal(feed.version, version)
    assert.equal(feed.stamp, getStamp(channel))
    assert.equal(feed.notes, RELEASES + '/tag/v' + version)
    assert.deepEqual(
      feed.files.map((file) => [file.name, file.url]),
      Object.keys(builds).map((name) => [
        name,
        DOWNLOADS + '/releases/v' + version + '/' + getLabelled(channel, name),
      ]),
    )
    for (const file of feed.files) {
      assert.equal(file.size, Buffer.byteLength(builds[file.name]))
      assert.equal(file.sha256, createHash('sha256').update(builds[file.name]).digest('hex'))
    }
  })
}

test('a stable file carries the version alone and a nightly file the whole stamp', () => {
  assert.equal(getLabelled('stable', 'numen-macos.dmg'), 'numen-2026.12.0-macos.dmg')
  assert.equal(
    getLabelled('nightly', 'numen-macos.dmg'),
    'numen-2026.12.1-nightly.2430-2430-b7d03a5-macos.dmg',
  )
})

for (const channel of Object.keys(RELEASE_RUNS)) {
  test(
    'a ' + channel + ' build stands in the folder of its version and on the shelf',
    (context) => {
      const runnerTemp = createRunnerTemp(context)
      const builds = stageRelease(channel, runnerTemp)
      const version = join(runnerTemp, 'upload', 'version')
      const shelf = join(runnerTemp, 'upload', 'shelf')
      const plain = Object.keys(builds)

      assert.deepEqual(
        readdirSync(version).sort(),
        [
          'PKGBUILD',
          'checksums.txt',
          'numen-nix.tar.gz',
          ...plain.map((name) => getLabelled(channel, name)),
        ].sort(),
      )
      assert.deepEqual(
        readdirSync(shelf).sort(),
        [
          'PKGBUILD',
          'checksums.txt',
          'latest.json',
          'numen-linux-amd64.AppImage.zsync',
          'numen-linux-arm64.AppImage.zsync',
          'numen-nix.tar.gz',
          ...plain,
        ].sort(),
      )
      for (const [name, content] of Object.entries(builds)) {
        assert.equal(readFileSync(join(shelf, name), 'utf8'), content)
        assert.equal(readFileSync(join(version, getLabelled(channel, name)), 'utf8'), content)
      }
      const readSums = (folder) =>
        readFileSync(join(folder, 'checksums.txt'), 'utf8').trim().split('\n').sort()
      assert.deepEqual(
        readSums(shelf),
        plain.map((name) => getSha256Line(builds[name], name)).sort(),
      )
      assert.deepEqual(
        readSums(version),
        plain.map((name) => getSha256Line(builds[name], getLabelled(channel, name))).sort(),
      )
    },
  )
}

test('the zsync file of each AppImage stands on the shelf beside it and is not in the feed', (context) => {
  const runnerTemp = createRunnerTemp(context)
  stageRelease('stable', runnerTemp)
  const { version } = RELEASE_RUNS.stable
  const shelf = join(runnerTemp, 'upload', 'shelf')
  const feed = JSON.parse(readFileSync(join(shelf, 'latest.json'), 'utf8'))

  for (const arch of ['amd64', 'arm64']) {
    const content = readFileSync(join(shelf, 'numen-linux-' + arch + '.AppImage.zsync'), 'utf8')
    assert.equal(content, 'an invented ' + arch + ' zsync of ' + version)
  }
  assert.deepEqual(
    feed.files.filter((file) => file.name.endsWith('.zsync')),
    [],
  )
})

for (const [channel, shelf] of [
  ['stable', 'latest'],
  ['nightly', 'nightly'],
]) {
  test('a ' + channel + ' AppImage looks for its updates on the ' + shelf + ' shelf', (context) => {
    const runnerTemp = createRunnerTemp(context)
    const step = getStep(readWorkflow('release'), 'appimage', 'Name the update channel')
    const output = join(runnerTemp, 'output')
    for (const arch of ['amd64', 'arm64']) {
      writeFileSync(output, '')
      const env = resolveEnv(step.env, { ...createContext(channel), 'matrix.arch': arch })
      const run = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step.run], {
        cwd: ROOT,
        encoding: 'utf8',
        env: {
          PATH: process.env.PATH,
          GITHUB_OUTPUT: output,
          ...readWorkflow('release').env,
          ...env,
        },
      })
      assert.equal(run.status, 0, run.stdout + run.stderr)
      assert.equal(
        readFileSync(output, 'utf8'),
        'information=zsync|' +
          DOWNLOADS +
          '/releases/' +
          shelf +
          '/numen-linux-' +
          arch +
          '.AppImage.zsync\n',
      )
    }
  })
}

for (const channel of Object.keys(RELEASE_RUNS)) {
  const name =
    'the Arch and Nix recipes of a ' +
    channel +
    ' release name the archive in the folder of the version on dl.numen.md'
  test(name, (context) => {
    const runnerTemp = createRunnerTemp(context)
    buildRecipes(channel, runnerTemp)
    const { version } = RELEASE_RUNS[channel]
    const archive =
      DOWNLOADS + '/releases/v' + version + '/' + getLabelled(channel, 'numen-linux-amd64.tar.gz')

    const recipe = readFileSync(join(runnerTemp, 'arch', 'PKGBUILD'), 'utf8')
    assert.equal(/^source=\(".*?::(.+)"\)$/mu.exec(recipe)?.[1], archive)
    const srcinfo = readFileSync(join(runnerTemp, 'arch', '.SRCINFO'), 'utf8')
    assert.equal(/^\tsource = .*?::(.+)$/mu.exec(srcinfo)?.[1], archive)
    assert.equal(readNixRelease(runnerTemp).url, archive)
  })
}

test('the release body links each file of the version on dl.numen.md', (context) => {
  const runnerTemp = createRunnerTemp(context)
  stageRelease('stable', runnerTemp)
  const { version } = RELEASE_RUNS.stable
  runStep(getStep(readWorkflow('release'), 'upload', 'Keep the index of the version'), {
    runnerTemp,
    context: createContext('stable'),
  })
  runStep(getStep(readWorkflow('release'), 'announce', 'Write the release body'), {
    runnerTemp,
    context: createContext('stable'),
  })
  const body = readFileSync(join(runnerTemp, 'body.md'), 'utf8')
  const links = [...body.matchAll(/^- \[(.+?)\]\((.+?)\)$/gmu)].map(([, name, url]) => [name, url])

  assert.ok(body.startsWith('## What is new\n\nInvented notes.\n'))
  const listed = readdirSync(join(runnerTemp, 'upload', 'version'))
    .filter((name) => name !== 'checksums.txt')
    .sort()
  assert.deepEqual(
    links,
    listed.map((name) => [name, DOWNLOADS + '/releases/v' + version + '/' + name]),
  )
})

// Guards the rule that the GitHub release holds the notes and the checksums, and the builds live on
// the download host.
test('the GitHub release carries only the checksums of the version and their signatures', () => {
  const step = getStep(readWorkflow('release'), 'announce', 'Create GitHub Release')
  assert.deepEqual(step.run.match(/"\$at\/[^"]+"/gu), [
    '"$at/checksums.txt"',
    '"$at/checksums.txt.sigstore.json"',
    '"$at/checksums.txt.intoto.jsonl"',
  ])
})

function writeFakeCurl(runnerTemp) {
  const tools = join(runnerTemp, 'tools')
  const log = join(runnerTemp, 'curl.log')
  mkdirSync(tools, { recursive: true })
  const script =
    '#!/usr/bin/env node\nrequire("node:fs").appendFileSync(' +
    JSON.stringify(log) +
    ', JSON.stringify(process.argv.slice(2)) + "\\n")\nprocess.stdout.write("201")\n'
  writeFileSync(join(tools, 'curl'), script, { mode: 0o755 })
  return { tools, log }
}

test('an upload puts every file of the folder under its path and the feed last', (context) => {
  const runnerTemp = createRunnerTemp(context)
  stageRelease('nightly', runnerTemp)
  const { tools, log } = writeFakeCurl(runnerTemp)
  const shelf = join(runnerTemp, 'upload', 'shelf')
  const run = spawnSync(
    'bash',
    [join(ROOT, '.github/scripts/bunny-upload.sh'), shelf, 'releases/nightly'],
    {
      encoding: 'utf8',
      env: {
        PATH: tools + ':' + process.env.PATH,
        ENDPOINT: 'storage.example.test',
        ZONE: 'zone',
        KEY: 'storage-key',
      },
    },
  )
  assert.equal(run.status, 0, run.stdout + run.stderr)

  const calls = readFileSync(log, 'utf8')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line))
  const uploaded = calls.map((args) => args[args.indexOf('-T') + 2])
  assert.equal(uploaded.at(-1), 'https://storage.example.test/zone/releases/nightly/latest.json')
  assert.deepEqual(
    uploaded.sort(),
    readdirSync(shelf)
      .map((name) => 'https://storage.example.test/zone/releases/nightly/' + name)
      .sort(),
  )
  for (const args of calls) {
    const file = args[args.indexOf('-T') + 1]
    assert.ok(args.includes('Checksum: ' + readSha256(file).toUpperCase()), file)
    assert.doesNotMatch(JSON.stringify(args), /storage-key/u)
  }
})

function selectOldReleases(listing, { now, pinned = [] }) {
  const run = spawnSync(
    'jq',
    [
      '-r',
      '--argjson',
      'now',
      String(now),
      '--argjson',
      'days',
      '14',
      '--argjson',
      'keep',
      '5',
      '--argjson',
      'pinned',
      JSON.stringify(pinned),
      '-f',
      join(ROOT, '.github/scripts/select-old-releases.jq'),
    ],
    { encoding: 'utf8', input: JSON.stringify(listing) },
  )
  assert.equal(run.status, 0, run.stderr)
  return run.stdout.split('\n').filter(Boolean).sort()
}

function createFolder(name, created) {
  return { IsDirectory: true, ObjectName: name, DateCreated: created }
}

const PRUNED_AT = Date.parse('2026-12-20T05:00:00Z') / 1000

test('the prune deletes the nightlies older than 14 days and keeps the newer ones', () => {
  const old = selectOldReleases(
    [
      createFolder('v2026.12.1-nightly.2400', '2026-12-05T02:10:00.512'),
      createFolder('v2026.12.1-nightly.2410', '2026-12-06T04:59:00.000'),
      createFolder('v2026.12.1-nightly.2420', '2026-12-06T05:01:00.000'),
      createFolder('v2026.12.1-nightly.2430', '2026-12-19T02:10:00.000'),
    ],
    { now: PRUNED_AT },
  )
  assert.deepEqual(old, ['v2026.12.1-nightly.2400', 'v2026.12.1-nightly.2410'])
})

test('the prune keeps the five newest stable releases by version, whatever their age', () => {
  const versions = [
    'v2026.9.0',
    'v2026.10.0',
    'v2026.10.1',
    'v2026.11.0',
    'v2026.11.10',
    'v2026.11.2',
    'v2026.12.0',
  ]
  const old = selectOldReleases(
    versions.map((name) => createFolder(name, '2026-12-19T00:00:00.000')),
    { now: PRUNED_AT },
  )
  assert.deepEqual(old, ['v2026.10.0', 'v2026.9.0'])
})

test('the prune never deletes a version a shelf names, nor a folder that is not a version', () => {
  const stable = ['v2026.7.0', 'v2026.8.0', 'v2026.9.0', 'v2026.10.0', 'v2026.11.0', 'v2026.12.0']
  const old = selectOldReleases(
    [
      createFolder('latest', '2025-01-01T00:00:00.000'),
      createFolder('nightly', '2025-01-01T00:00:00.000'),
      createFolder('v2026.12.1-nightly.2300', '2026-11-01T00:00:00.000'),
      createFolder('v2026.12.1-nightly.2200', '2026-10-01T00:00:00.000'),
      ...stable.map((name) => createFolder(name, '2026-01-01T00:00:00.000')),
      { IsDirectory: false, ObjectName: 'v2026.1.0', DateCreated: '2020-01-01T00:00:00.000' },
    ],
    { now: PRUNED_AT, pinned: ['v2026.7.0', 'v2026.12.1-nightly.2300'] },
  )
  assert.deepEqual(old, ['v2026.12.1-nightly.2200'])
})

// Guards the rule that only the jobs that write the version and the shelf hold the key of the
// download host.
test('only the upload and feed jobs talk to Bunny', () => {
  const { jobs } = readWorkflow('release')
  for (const name of ['upload', 'feed']) {
    assert.ok(jobs[name], 'the workflow has no job ' + name)
    assert.equal(jobs[name].environment, 'production')
  }
  assert.equal(jobs.stage.environment, undefined)
  assert.equal(jobs.sign.environment, undefined)
  for (const [name, job] of Object.entries(jobs)) {
    if (name !== 'upload' && name !== 'feed')
      assert.doesNotMatch(JSON.stringify(job), BUNNY, 'job ' + name + ' talks to Bunny')
  }
})

// Guards the rule that nothing names a version before its files are up, and the feed never names a
// version whose release is not yet on GitHub.
test('the version is uploaded before the release, and the feed after it', () => {
  const { jobs } = readWorkflow('release')
  assert.ok(jobs.upload.needs.includes('sign'))
  assert.ok(jobs.announce.needs.includes('upload'))
  assert.match(jobs.announce.if, /needs\.upload\.result == 'success'/u)
  assert.ok(jobs.feed.needs.includes('announce'))
  assert.match(jobs.feed.if, /needs\.announce\.result == 'success'/u)
})

// Guards the rule that the prune of the download host is one job, in the production environment.
test('the release prune runs in the production environment', () => {
  const { jobs } = readWorkflow('release-prune')
  assert.deepEqual(Object.keys(jobs), ['prune'])
  assert.equal(jobs.prune.environment, 'production')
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

const UNSIGNED_EXECUTABLE_MEMORY =
  /<key>com\.apple\.security\.cs\.allow-unsigned-executable-memory<\/key>\s*<true\/>/u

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
  const requirement =
    'require github.com/tetratelabs/wazero v1.12.0\n\nreplace github.com/tetratelabs/wazero => ../wazero\n'
  writeGoModule(source, {
    'go.mod':
      'module example.test/' + name + '\n\ngo 1.22\n\n' + (importsWazero ? requirement : ''),
    'main.go': importsWazero
      ? 'package main\n\nimport "github.com/tetratelabs/wazero"\n\nfunc main() { println(wazero.NewRuntimeConfig()) }\n'
      : 'package main\n\nfunc main() { println(1) }\n',
  })
  const binary = join(
    runnerTemp,
    'Numen Notes.app',
    'Contents',
    'Resources',
    'plugins',
    name,
    'bin',
    name,
  )
  const build = spawnSync('go', ['build', '-o', binary, '.'], {
    cwd: source,
    encoding: 'utf8',
    env: {
      ...process.env,
      GOWORK: 'off',
      GOFLAGS: '-mod=mod',
      GOPROXY: 'off',
      GOTOOLCHAIN: 'local',
    },
  })
  assert.equal(build.status, 0, 'go build of ' + name + ' failed:\n' + build.stderr)
  return binary
}

function writeFakeCodesign(runnerTemp) {
  const tools = join(runnerTemp, 'tools')
  const log = join(runnerTemp, 'codesign.log')
  mkdirSync(tools, { recursive: true })
  const script =
    '#!/usr/bin/env node\nrequire("node:fs").appendFileSync(' +
    JSON.stringify(log) +
    ', JSON.stringify(process.argv.slice(2)) + "\\n")\n'
  writeFileSync(join(tools, 'codesign'), script, { mode: 0o755 })
  return { tools, log }
}

function readEntitlements(log, target) {
  const calls = readFileSync(log, 'utf8')
    .trim()
    .split('\n')
    .map((line) => JSON.parse(line))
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
  mkdirSync(join(runnerTemp, 'Numen Cards.app'), { recursive: true })
  const { tools, log } = writeFakeCodesign(runnerTemp)
  const step = getStep(readWorkflow('release'), 'macos', 'Sign application bundle')

  const run = spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step.run], {
    cwd: ROOT,
    encoding: 'utf8',
    env: {
      PATH: tools + ':' + process.env.PATH,
      HOME: runnerTemp,
      RUNNER_TEMP: runnerTemp,
      KEYCHAIN: 'signing.keychain-db',
      IDENTITY: 'ABC123',
    },
  })
  assert.equal(run.status, 0, step.name + ' failed:\n' + run.stdout + run.stderr)

  assert.match(readEntitlements(log, pdf), UNSIGNED_EXECUTABLE_MEMORY)
  assert.doesNotMatch(readEntitlements(log, epub), UNSIGNED_EXECUTABLE_MEMORY)
  assert.doesNotMatch(
    readEntitlements(log, join(runnerTemp, 'Numen Notes.app')),
    UNSIGNED_EXECUTABLE_MEMORY,
  )
})

function buildWindowsBinary(runnerTemp, name, ldflags) {
  const source = join(runnerTemp, 'source', name)
  writeGoModule(source, {
    'go.mod': 'module example.test/' + name + '\n\ngo 1.22\n',
    'main.go': 'package main\n\nfunc main() { println(1) }\n',
  })
  const binary = join(runnerTemp, name + '.exe')
  const build = spawnSync(
    'go',
    ['build', '-buildvcs=false', '-ldflags', ldflags, '-o', binary, '.'],
    {
      cwd: source,
      encoding: 'utf8',
      env: {
        ...process.env,
        GOOS: 'windows',
        GOARCH: 'amd64',
        GOWORK: 'off',
        GOPROXY: 'off',
        GOTOOLCHAIN: 'local',
      },
    },
  )
  assert.equal(build.status, 0, 'go build of ' + name + ' failed:\n' + build.stderr)
  return binary
}

function checkWindowsGui(binary) {
  return spawnSync('bash', [join(ROOT, '.github/scripts/check-windows-gui.sh'), binary], {
    encoding: 'utf8',
  })
}

// Guards the check the Windows build runs on numen-notes.exe and numen-cards.exe: a console program
// opens a console window beside the app.
test('the Windows build accepts a window program and refuses a console program', (context) => {
  const runnerTemp = createRunnerTemp(context)

  const windowProgram = checkWindowsGui(
    buildWindowsBinary(runnerTemp, 'window', '-H windowsgui -s -w'),
  )
  assert.equal(
    windowProgram.status,
    0,
    'the check refused a window program:\n' + windowProgram.stderr,
  )

  const consoleProgram = checkWindowsGui(buildWindowsBinary(runnerTemp, 'console', '-s -w'))
  assert.notEqual(consoleProgram.status, 0, 'the check accepted a console program')
  assert.match(consoleProgram.stderr, /subsystem 3/u)
})

const STORE_IDENTITY = {
  "vars.MSSTORE_IDENTITY_NAME || 'Numen.Placeholder'": 'JivaStudio.Numen',
  "vars.MSSTORE_PUBLISHER || 'CN=Numen Placeholder'": 'CN=6F0B2A41-90C3-4E5D-8A7B-1C2D3E4F5A6B',
  "vars.MSSTORE_PUBLISHER_DISPLAY_NAME || 'Numen Placeholder'": 'Jiva & Studio',
}

function stageStorePackage(runnerTemp, version) {
  writeFileSync(join(runnerTemp, 'numen-notes.exe'), 'an invented numen-notes.exe')
  writeFileSync(join(runnerTemp, 'numen-cards.exe'), 'an invented numen-cards.exe')
  mkdirSync(join(runnerTemp, 'plugins', 'md.numen.notes'), { recursive: true })
  writeFileSync(join(runnerTemp, 'plugins', 'md.numen.notes', 'manifest.json'), '{}')
  const context = { ...STORE_IDENTITY, 'needs.naming.outputs.version': version }
  const step = getStep(readWorkflow('release'), 'windows', 'Stage the Microsoft Store package')
  return spawnSync('bash', ['--noprofile', '--norc', '-eo', 'pipefail', '-c', step.run], {
    cwd: ROOT,
    encoding: 'utf8',
    env: {
      PATH: process.env.PATH,
      HOME: runnerTemp,
      RUNNER_TEMP: runnerTemp,
      ...resolveEnv(step.env, context),
    },
  })
}

function readApplications(manifest) {
  return [...manifest.matchAll(/<Application (.*?)>/gu)].map(([, attributes]) =>
    Object.fromEntries(
      [...attributes.matchAll(/(\w+)="([^"]*)"/gu)].map(([, name, value]) => [name, value]),
    ),
  )
}

for (const [channel, packageVersion] of [
  ['stable', '2026.12.0.0'],
  ['nightly', '2026.12.1.0'],
]) {
  const name =
    'the Store package of a ' + channel + ' release holds both windows as full-trust applications'
  test(name, (context) => {
    const runnerTemp = createRunnerTemp(context)
    const staged = stageStorePackage(runnerTemp, RELEASE_RUNS[channel].version)
    assert.equal(staged.status, 0, staged.stdout + staged.stderr)
    const layout = join(runnerTemp, 'msix')
    const manifest = readFileSync(join(layout, 'AppxManifest.xml'), 'utf8')

    assert.ok(manifest.startsWith('<?xml'), 'the manifest does not start with the XML declaration')
    assert.match(
      manifest,
      /<Identity Name="JivaStudio\.Numen" Publisher="CN=6F0B2A41-90C3-4E5D-8A7B-1C2D3E4F5A6B" Version="([^"]+)"/u,
    )
    assert.equal(/ Version="([^"]+)"/u.exec(manifest)?.[1], packageVersion)
    assert.match(manifest, /<PublisherDisplayName>Jiva &amp; Studio<\/PublisherDisplayName>/u)
    assert.match(manifest, /<rescap:Capability Name="runFullTrust" \/>/u)
    const applications = readApplications(manifest)
    assert.deepEqual(
      applications.map(({ Id, Executable, EntryPoint }) => [Id, Executable, EntryPoint]),
      [
        ['Notes', 'numen-notes.exe', 'Windows.FullTrustApplication'],
        ['Cards', 'numen-cards.exe', 'Windows.FullTrustApplication'],
      ],
    )
    for (const { Executable } of applications)
      assert.ok(statSync(join(layout, Executable)).isFile())
    assert.ok(statSync(join(layout, 'plugins', 'md.numen.notes', 'manifest.json')).isFile())

    const logos = [...manifest.matchAll(/Logo(?:>|=")(Assets\\[^<"]+)\.png/gu)].map(
      ([, logo]) => logo,
    )
    assert.equal(logos.length, 5)
    for (const logo of logos) {
      const drawing = join(layout, ...logo.split('\\')) + '.scale-100.png'
      assert.ok(
        statSync(drawing, { throwIfNoEntry: false })?.isFile(),
        logo + ' has no drawing at scale 100',
      )
    }
  })
}

test('the Store package refuses a version Windows cannot take', (context) => {
  for (const version of ['2026.12.70000', '2026.12.1.4', 'nightly']) {
    const staged = stageStorePackage(createRunnerTemp(context), version)
    assert.notEqual(staged.status, 0, 'the step took version ' + version)
  }
})

// Guards the rule that an unsigned package is a workflow artifact and never a release file.
test('the Store package is not staged as a release file', () => {
  const { jobs } = readWorkflow('release')
  const pattern = jobs.stage.steps.find((step) =>
    step.uses?.startsWith('actions/download-artifact'),
  )?.with?.pattern
  assert.ok(pattern, 'the stage job downloads no artifacts by pattern')
  const matches = new RegExp('^' + pattern.replaceAll('*', '.*') + '$', 'u')
  const uploads = [...jobs.windows.steps, ...jobs.store.steps].filter((step) =>
    step.uses?.startsWith('actions/upload-artifact'),
  )
  const storeArtifacts = uploads
    .map((step) => step.with.name)
    .filter((name) => !name.startsWith('numen-windows-amd64'))
  assert.deepEqual(storeArtifacts, ['msix-layout', 'msstore-windows-amd64'])
  for (const name of storeArtifacts)
    assert.doesNotMatch(name, matches, name + ' would be staged as a release file')
})
