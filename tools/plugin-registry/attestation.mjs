/**
 * Build provenance verification for plugin and application release artifacts using GitHub Artifact
 * Attestations (Sigstore / SLSA v1).
 */
import { findTool, runTool } from '../shared/tools.mjs'
import { createCheck } from './checks.mjs'

/** The SLSA provenance predicate type required for verified builds. */
export const SLSA_PROVENANCE_V1 = 'https://slsa.dev/provenance/v1'

const GITHUB_HOSTED = 'github-hosted'

/**
 * Parses the JSON output of `gh attestation verify --format json`. Returns an empty array when the
 * output is not a JSON array.
 *
 * @param {string} stdout
 * @returns {unknown[]}
 */
export const parseAttestationOutput = (stdout) => {
  if (typeof stdout !== 'string' || stdout.trim() === '') return []
  try {
    const parsed = JSON.parse(stdout)
    return Array.isArray(parsed) ? parsed : []
  } catch {
    return []
  }
}

const readCertificate = (record) => record?.verificationResult?.signature?.certificate ?? null

const readStatement = (record) => record?.verificationResult?.statement ?? null

const getCommitUrl = (repo, commit) => `https://github.com/${repo}/tree/${commit}`

const getRunUrl = (statement) => {
  const invocationId = statement?.predicate?.runDetails?.metadata?.invocationId
  return typeof invocationId === 'string' && invocationId.startsWith('https://github.com/')
    ? invocationId
    : null
}

/**
 * Evaluates verified attestation records against an exact-match policy. Every field is compared
 * with strict equality against the trusted signer allowlist, immutable commit SHA, runner
 * environment and repository identifiers.
 *
 * @param {unknown[]} records - parsed records from `gh attestation verify --format json`
 * @param {object} policy
 * @param {string} policy.repo - expected `owner/name`
 * @param {string} policy.commitSha - expected immutable git commit SHA
 * @param {readonly string[]} policy.trustedSigners - exact allowed `buildSignerURI` values
 * @param {string | null} [policy.repoId] - expected immutable GitHub repository ID
 * @param {string | null} [policy.ownerId] - expected immutable GitHub owner ID
 * @returns {{ ok: true, provenance: object } | { ok: false, error: string }}
 */
export const evaluateAttestationRecords = (records, policy) => {
  if (!Array.isArray(records) || records.length === 0) {
    return { ok: false, error: 'No verified attestations returned.' }
  }
  if (!policy.commitSha) {
    return { ok: false, error: 'Release commit SHA is unknown.' }
  }
  if (!Array.isArray(policy.trustedSigners) || policy.trustedSigners.length === 0) {
    return { ok: false, error: 'No trusted signers configured.' }
  }

  const allowedSigners = new Set(policy.trustedSigners)
  const expectedRepoUri = `https://github.com/${policy.repo}`
  let lastError = 'No matching SLSA provenance attestation found.'

  for (const record of records) {
    const statement = readStatement(record)
    const cert = readCertificate(record)
    if (!statement || !cert) {
      lastError = 'Attestation record is missing statement or certificate.'
      continue
    }
    if (statement.predicateType !== SLSA_PROVENANCE_V1) {
      lastError = `Unexpected predicate type: ${String(statement.predicateType)}.`
      continue
    }
    if (cert.runnerEnvironment !== GITHUB_HOSTED) {
      lastError = `Untrusted runner environment: ${String(cert.runnerEnvironment)}.`
      continue
    }
    if (cert.sourceRepositoryURI !== expectedRepoUri) {
      lastError = `Source repository mismatch: ${String(cert.sourceRepositoryURI)}.`
      continue
    }
    if (cert.sourceRepositoryDigest !== policy.commitSha) {
      lastError = `Source commit mismatch: got ${String(cert.sourceRepositoryDigest)}, expected ${policy.commitSha}.`
      continue
    }
    if (!allowedSigners.has(cert.buildSignerURI)) {
      lastError = `Untrusted signer workflow: ${String(cert.buildSignerURI)}.`
      continue
    }
    const certRepoId = cert.sourceRepositoryId ? String(cert.sourceRepositoryId) : null
    const certOwnerId = cert.sourceRepositoryOwnerId ? String(cert.sourceRepositoryOwnerId) : null
    if (policy.repoId && certRepoId !== String(policy.repoId)) {
      lastError = `Repository ID mismatch: got ${String(certRepoId)}, expected ${String(policy.repoId)}.`
      continue
    }
    if (policy.ownerId && certOwnerId !== String(policy.ownerId)) {
      lastError = `Repository owner ID mismatch: got ${String(certOwnerId)}, expected ${String(policy.ownerId)}.`
      continue
    }

    return {
      ok: true,
      provenance: {
        commit: cert.sourceRepositoryDigest,
        commitUrl: getCommitUrl(policy.repo, cert.sourceRepositoryDigest),
        runUrl: getRunUrl(statement),
        signerUri: cert.buildSignerURI,
        repoId: certRepoId,
        ownerId: certOwnerId,
      },
    }
  }

  return { ok: false, error: lastError }
}

/**
 * Verifies the build provenance of an artifact file using `gh attestation verify --format json`
 * and strict policy evaluation.
 *
 * @param {object} options
 * @param {string} options.repo
 * @param {string} options.file
 * @param {string | null} options.commitSha
 * @param {readonly string[]} options.trustedSigners
 * @param {string | null} [options.repoId]
 * @param {string | null} [options.ownerId]
 * @returns {Promise<{ check: { id: string, status: string, detail: string }, provenance: object | null }>}
 */
export const verifyFileAttestation = async ({
  repo,
  file,
  commitSha,
  trustedSigners,
  repoId = null,
  ownerId = null,
}) => {
  if (!findTool('gh')) {
    return {
      check: createCheck('attestation', 'skipped', 'gh is not installed.'),
      provenance: null,
    }
  }
  if (!commitSha) {
    return {
      check: createCheck('attestation', 'fail', 'Release commit SHA is unknown.'),
      provenance: null,
    }
  }
  if (!Array.isArray(trustedSigners) || trustedSigners.length === 0) {
    return {
      check: createCheck('attestation', 'fail', 'No trusted signers configured.'),
      provenance: null,
    }
  }

  const result = runTool(
    'gh',
    [
      'attestation',
      'verify',
      file,
      '--repo',
      repo,
      '--deny-self-hosted-runners',
      '--predicate-type',
      SLSA_PROVENANCE_V1,
      '--format',
      'json',
    ],
    { encoding: 'utf8' },
  )
  if (result.status !== 0) {
    return {
      check: createCheck('attestation', 'fail', (result.stderr || 'Not verified.').trim()),
      provenance: null,
    }
  }

  const evaluated = evaluateAttestationRecords(parseAttestationOutput(result.stdout), {
    repo,
    commitSha,
    trustedSigners,
    repoId,
    ownerId,
  })
  if (!evaluated.ok) {
    return { check: createCheck('attestation', 'fail', evaluated.error), provenance: null }
  }

  return {
    check: createCheck('attestation', 'pass', 'Build provenance verified.'),
    provenance: evaluated.provenance,
  }
}
