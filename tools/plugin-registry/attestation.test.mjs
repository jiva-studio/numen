import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import test from 'node:test'
import {
  DEFAULT_PREDICATE_TYPES,
  evaluateAttestationRecords,
  parseAttestationOutput,
} from './attestation.mjs'
import { createCheck } from './checks.mjs'
import { collectExternal, createGitHub, readArtifactPlatform } from './external.mjs'
import { INTERNAL_REPO, RELEASE_FEED, verifyInternalRelease } from './internal.mjs'

const REPO = 'someone/word-count'
const COMMIT = '0123456789abcdef0123456789abcdef01234567'
const getSha256 = (text) => createHash('sha256').update(text).digest('hex')
const TRUSTED_SIGNER =
  'https://github.com/jiva-studio/numen/.github/workflows/plugin-build.yml@refs/tags/plugin-builder-v1'
const RUN_URL = `https://github.com/${REPO}/actions/runs/987654321`

const createRecord = (overrides = {}) => ({
  verificationResult: {
    statement: {
      predicateType: overrides.predicateType ?? DEFAULT_PREDICATE_TYPES[0],
      predicate: {
        runDetails: {
          metadata: {
            invocationId: overrides.invocationId ?? RUN_URL,
          },
        },
      },
    },
    signature: {
      certificate: {
        runnerEnvironment: overrides.runnerEnvironment ?? 'github-hosted',
        sourceRepositoryURI: overrides.sourceRepositoryURI ?? `https://github.com/${REPO}`,
        sourceRepositoryDigest: overrides.sourceRepositoryDigest ?? COMMIT,
        buildSignerURI: overrides.buildSignerURI ?? TRUSTED_SIGNER,
        sourceRepositoryId: overrides.sourceRepositoryId ?? '1001',
        sourceRepositoryOwnerId: overrides.sourceRepositoryOwnerId ?? '2002',
      },
    },
  },
})

const POLICY = {
  repo: REPO,
  commitSha: COMMIT,
  trustedSigners: [TRUSTED_SIGNER],
  repoId: '1001',
  ownerId: '2002',
}

test('accepts a valid SLSA v1 attestation and extracts provenance links', () => {
  const result = evaluateAttestationRecords([createRecord()], POLICY)
  assert.equal(result.ok, true)
  assert.deepEqual(result.provenance, {
    commit: COMMIT,
    commitUrl: `https://github.com/${REPO}/tree/${COMMIT}`,
    runUrl: RUN_URL,
    signerUri: TRUSTED_SIGNER,
    predicateType: DEFAULT_PREDICATE_TYPES[0],
    runnerEnvironment: 'github-hosted',
    repoId: '1001',
    ownerId: '2002',
  })
})

test('rejects empty or non-array gh attestation output', () => {
  assert.deepEqual(parseAttestationOutput(''), [])
  assert.deepEqual(parseAttestationOutput('{}'), [])
  assert.deepEqual(parseAttestationOutput('not json'), [])
  const result = evaluateAttestationRecords([], POLICY)
  assert.equal(result.ok, false)
})

test('rejects lookalike signer workflow paths and regex-metacharacter spoofs', () => {
  const suffixAttack = createRecord({
    buildSignerURI: `${TRUSTED_SIGNER}.malicious.yml`,
  })
  assert.equal(evaluateAttestationRecords([suffixAttack], POLICY).ok, false)

  const regexDotAttack = createRecord({
    buildSignerURI: TRUSTED_SIGNER.replace('plugin-build.yml', 'plugin-buildXyml'),
  })
  assert.equal(evaluateAttestationRecords([regexDotAttack], POLICY).ok, false)

  const callerOwnWorkflow = createRecord({
    buildSignerURI: `https://github.com/${REPO}/.github/workflows/release.yml@refs/tags/v1.0.0`,
  })
  assert.equal(evaluateAttestationRecords([callerOwnWorkflow], POLICY).ok, false)
})

test('rejects self-hosted runners by default and supports extensible policy allowlists', () => {
  const result = evaluateAttestationRecords(
    [createRecord({ runnerEnvironment: 'self-hosted' })],
    POLICY,
  )
  assert.equal(result.ok, false)
  assert.match(result.error, /runner/i)

  const customPredicate = 'https://slsa.dev/provenance/v1.1'
  const customPolicy = {
    ...POLICY,
    predicateTypes: [customPredicate],
    runnerEnvironments: ['github-hosted', 'numen-managed'],
  }
  const allowed = evaluateAttestationRecords(
    [createRecord({ predicateType: customPredicate, runnerEnvironment: 'numen-managed' })],
    customPolicy,
  )
  assert.equal(allowed.ok, true)
})

test('rejects an artifact built from a different commit than the release tag', () => {
  const otherCommit = 'ffffffffffffffffffffffffffffffffffffffff'
  const result = evaluateAttestationRecords(
    [createRecord({ sourceRepositoryDigest: otherCommit })],
    POLICY,
  )
  assert.equal(result.ok, false)
  assert.match(result.error, /commit/i)
})

test('rejects repository or owner ID changes (SlugFest repo-jacking)', () => {
  const swappedRepo = createRecord({ sourceRepositoryId: '9999' })
  assert.equal(evaluateAttestationRecords([swappedRepo], POLICY).ok, false)

  const swappedOwner = createRecord({ sourceRepositoryOwnerId: '8888' })
  assert.equal(evaluateAttestationRecords([swappedOwner], POLICY).ok, false)
})

test('readArtifactPlatform ignores signature and checksum sidecar files', () => {
  assert.deepEqual(readArtifactPlatform('word-count-linux-amd64.tar.gz'), {
    platform: 'linux',
    arch: 'amd64',
  })
  assert.equal(readArtifactPlatform('word-count-linux-amd64.tar.gz.sigstore.json'), null)
  assert.equal(readArtifactPlatform('word-count-linux-amd64.tar.gz.intoto.jsonl'), null)
  assert.equal(readArtifactPlatform('word-count-linux-amd64.tar.gz.sha256'), null)
})

test('collectExternal invalidates cache when an asset is swapped or a signer is revoked', async () => {
  const outDir = mkdtempSync(join(tmpdir(), 'plugin-attest-test-'))
  try {
    const assetUrl = 'https://downloads.example/word-count-linux-amd64.tar.gz'
    let assetBytes = Buffer.from('original-archive')
    let assetSize = assetBytes.length
    let verifyCalls = 0
    const routes = () => ({
      [`https://api.github.com/repos/${REPO}/releases/latest`]: {
        etag: '"etag-1"',
        json: {
          tag_name: 'v1.0.0',
          published_at: '2026-12-01T00:00:00Z',
          assets: [
            {
              name: 'word-count-linux-amd64.tar.gz',
              size: assetSize,
              browser_download_url: assetUrl,
            },
          ],
        },
      },
      [`https://api.github.com/repos/${REPO}/git/ref/tags/v1.0.0`]: {
        json: { object: { type: 'commit', sha: COMMIT } },
      },
      [`https://raw.githubusercontent.com/${REPO}/${COMMIT}/manifest.json`]: {
        text: JSON.stringify({
          id: 'org.someone.word-count',
          name: 'Word Count',
          version: '1.0.0',
          contributes: { category: 'tools' },
        }),
      },
      [`https://raw.githubusercontent.com/${REPO}/${COMMIT}/README.md`]: {
        text: '# Word Count\n\nIntro.\n\n<!-- more -->\n',
      },
      [`https://api.github.com/repos/${REPO}`]: { json: { license: { spdx_id: 'MIT' } } },
      [`https://api.github.com/repos/${REPO}/releases?per_page=30`]: { json: [] },
      [assetUrl]: { body: assetBytes },
    })

    const fetcher = async (url, init = {}) => {
      const route = routes()[url]
      if (!route) return new Response('', { status: 404 })
      if (route.etag && init.headers?.['If-None-Match'] === route.etag) {
        return new Response(null, { status: 304 })
      }
      const headers = route.etag ? { etag: route.etag } : {}
      if (route.json) return new Response(JSON.stringify(route.json), { status: 200, headers })
      return new Response(route.body ?? route.text, { status: 200, headers })
    }

    const verifiers = {
      canVerifyAttestation: () => true,
      verifyAttestation: async ({ trustedSigners }) => {
        verifyCalls += 1
        if (!trustedSigners.includes(TRUSTED_SIGNER)) {
          return {
            check: createCheck('attestation', 'fail', 'Untrusted signer.'),
            provenance: null,
          }
        }
        return {
          check: createCheck('attestation', 'pass', 'Build provenance verified.'),
          provenance: {
            commit: COMMIT,
            commitUrl: `https://github.com/${REPO}/tree/${COMMIT}`,
            runUrl: RUN_URL,
            signerUri: TRUSTED_SIGNER,
            repoId: '1001',
            ownerId: '2002',
          },
        }
      },
      inspectRelease: async () => null,
      scanRelease: async () => null,
    }

    const source = {
      id: 'org.someone.word-count',
      repo: REPO,
      author: 'Someone',
      repoId: '1001',
      ownerId: '2002',
    }
    const first = await collectExternal(source, {
      github: createGitHub({ fetcher }),
      previousById: new Map(),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      verifiers,
      trustedSigners: [TRUSTED_SIGNER],
    })
    assert.equal(verifyCalls, 1)
    assert.equal(first.provenance.commit, COMMIT)
    assert.equal(first.source.commit, COMMIT)

    // Swapping the asset under the same tag and published_at must re-verify.
    assetBytes = Buffer.from('swapped-longer-archive')
    assetSize = assetBytes.length
    const second = await collectExternal(source, {
      github: createGitHub({
        fetcher: async (url) => fetcher(url, {}),
      }),
      previousById: new Map([[source.id, first]]),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      verifiers,
      trustedSigners: [TRUSTED_SIGNER],
    })
    assert.equal(verifyCalls, 2)
    assert.notEqual(second.artifacts[0].sha256, first.artifacts[0].sha256)

    // Revoking the signer must bypass 304 cache and fail verification.
    const revoked = await collectExternal(source, {
      github: createGitHub({ fetcher }),
      previousById: new Map([[source.id, second]]),
      knownSizes: new Map(),
      getSize: async () => null,
      outDir,
      verifiers,
      trustedSigners: [
        'https://github.com/jiva-studio/numen/.github/workflows/plugin-build.yml@refs/tags/plugin-builder-v2',
      ],
    })
    assert.equal(verifyCalls, 3)
    assert.equal(revoked.checks.find((one) => one.id === 'attestation').status, 'fail')
    assert.equal(revoked.provenance, null)
  } finally {
    rmSync(outDir, { recursive: true, force: true })
  }
})

test('verifyInternalRelease verifies each build the release feed names and returns provenance', async () => {
  const assetUrl = 'https://dl.numen.md/releases/v0.10.0/numen-0.10.0-linux-amd64.tar.gz'
  const routes = {
    [`https://api.github.com/repos/${INTERNAL_REPO}/releases/latest`]: {
      json: { tag_name: 'v0.10.0', assets: [] },
    },
    [RELEASE_FEED]: {
      json: {
        version: '0.10.0',
        files: [
          {
            name: 'numen-linux-amd64.tar.gz',
            url: assetUrl,
            size: 19,
            sha256: getSha256('numen-release-bytes'),
          },
        ],
      },
    },
    [`https://api.github.com/repos/${INTERNAL_REPO}/git/ref/tags/v0.10.0`]: {
      json: { object: { type: 'commit', sha: COMMIT } },
    },
    [assetUrl]: { body: Buffer.from('numen-release-bytes') },
  }
  const github = createGitHub({
    fetcher: async (url) => {
      const route = routes[url]
      if (!route) return new Response('', { status: 404 })
      if (route.json) return new Response(JSON.stringify(route.json), { status: 200 })
      return new Response(route.body, { status: 200 })
    },
  })

  const result = await verifyInternalRelease({
    github,
    trustedSigners: [TRUSTED_SIGNER],
    verifiers: {
      canVerifyAttestation: () => true,
      verifyAttestation: async ({ repo, commitSha, file }) => {
        assert.ok(file.endsWith('/numen-0.10.0-linux-amd64.tar.gz'), file)
        assert.equal(repo, INTERNAL_REPO)
        assert.equal(commitSha, COMMIT)
        return {
          check: createCheck('attestation', 'pass', 'Build provenance verified.'),
          provenance: {
            commit: COMMIT,
            commitUrl: `https://github.com/${INTERNAL_REPO}/tree/${COMMIT}`,
            runUrl: `https://github.com/${INTERNAL_REPO}/actions/runs/555`,
            signerUri: TRUSTED_SIGNER,
            repoId: '1',
            ownerId: '2',
          },
        }
      },
    },
  })

  assert.equal(result.check.status, 'pass')
  assert.equal(result.provenance.commit, COMMIT)
})

test('verifyInternalRelease skips when the release feed names another version than the latest release', async () => {
  const routes = {
    [`https://api.github.com/repos/${INTERNAL_REPO}/releases/latest`]: {
      json: { tag_name: 'v0.10.1' },
    },
    [`https://api.github.com/repos/${INTERNAL_REPO}/git/ref/tags/v0.10.1`]: {
      json: { object: { type: 'commit', sha: COMMIT } },
    },
    [RELEASE_FEED]: { json: { version: '0.10.0', files: [] } },
  }
  const github = createGitHub({
    fetcher: async (url) =>
      routes[url]
        ? new Response(JSON.stringify(routes[url].json), { status: 200 })
        : new Response('', { status: 404 }),
  })
  const result = await verifyInternalRelease({
    github,
    trustedSigners: [TRUSTED_SIGNER],
    verifiers: {
      canVerifyAttestation: () => true,
      verifyAttestation: async () => assert.fail('nothing is verified'),
    },
  })
  assert.equal(result.check.status, 'skipped')
  assert.equal(result.provenance, null)
  assert.equal(result.commit, COMMIT)
})

const createReleaseStand = () => {
  const assetUrl = 'https://dl.numen.md/releases/v0.10.0/numen-0.10.0-linux-amd64.tar.gz'
  const stand = { bytes: 'build', sha256: getSha256('build'), downloads: 0, verifications: 0 }
  const answer = (url) => {
    if (url === `https://api.github.com/repos/${INTERNAL_REPO}/releases/latest`)
      return JSON.stringify({ tag_name: 'v0.10.0' })
    if (url === `https://api.github.com/repos/${INTERNAL_REPO}/git/ref/tags/v0.10.0`)
      return JSON.stringify({ object: { type: 'commit', sha: COMMIT } })
    if (url === RELEASE_FEED)
      return JSON.stringify({ version: '0.10.0', files: [{ url: assetUrl, sha256: stand.sha256 }] })
    assert.equal(url, assetUrl)
    stand.downloads += 1
    return stand.bytes
  }
  const github = createGitHub({ fetcher: async (url) => new Response(answer(url)) })
  stand.verify = (verified, trustedSigners = [TRUSTED_SIGNER]) =>
    verifyInternalRelease({
      github,
      trustedSigners,
      verified,
      verifiers: {
        canVerifyAttestation: () => true,
        verifyAttestation: async () => {
          stand.verifications += 1
          return {
            check: createCheck('attestation', 'pass', 'Build provenance verified.'),
            provenance: { commit: COMMIT, signerUri: TRUSTED_SIGNER },
          }
        },
      },
    })
  return stand
}

test('verifyInternalRelease downloads no build of a release it has verified', async () => {
  const stand = createReleaseStand()
  const first = await stand.verify(null)
  const second = await stand.verify(first.verified)
  assert.equal(stand.downloads, 1)
  assert.deepEqual(second, first)
})

test('verifyInternalRelease verifies again when a build or the trusted signers change', async () => {
  const stand = createReleaseStand()
  const first = await stand.verify(null)
  await stand.verify(first.verified, [`${TRUSTED_SIGNER}-next`])
  assert.equal(stand.verifications, 2)
  stand.bytes = 'another build'
  stand.sha256 = getSha256('another build')
  await stand.verify(first.verified)
  assert.equal(stand.verifications, 3)
})

test('verifyInternalRelease fails a build whose bytes are not those the feed names', async () => {
  const stand = createReleaseStand()
  stand.bytes = 'replaced build'
  const result = await stand.verify(null)
  assert.equal(result.check.status, 'fail')
  assert.equal(result.provenance, null)
  assert.equal(result.verified, undefined)
  assert.equal(stand.verifications, 0)
})
