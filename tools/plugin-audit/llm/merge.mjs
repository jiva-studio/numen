/**
 * Merges Layer 1 and Layer 2 findings. A Layer 1 critical finding fails the audit whatever the
 * agent answers. A Layer 1 warning only points the agent at code to read: an exec call is what a
 * wrapper of a command-line tool does, so the agent's verdict and its own findings set the status.
 */
import { PROMPT_VERSION } from './prompt.mjs'

/** The share of the source code an agent must read for its audit to pass rather than be partial. */
const FULL_READ_SHARE = 0.9

const DEFAULT_SUMMARIES = {
  partial: 'The agent read only part of the source code.',
  fail: 'Static analysis detected critical security issues.',
  warn: 'Static analysis flagged items requiring review.',
  pass: 'No security issues detected.',
}

const STATUS_RANK = { pass: 0, partial: 1, warn: 2, fail: 3 }

const maxStatus = (a, b) => (STATUS_RANK[a] >= STATUS_RANK[b] ? a : b)

const statusFromFindings = (findings) => {
  if (findings.some((item) => item.severity === 'critical')) return 'fail'
  if (findings.some((item) => item.severity === 'warning')) return 'warn'
  return 'pass'
}

/**
 * Merges Layer 1 static findings and Layer 2 LLM results. The status is the agent's, raised to
 * the most severe of its findings, and fail when Layer 1 found anything critical. A pass of an
 * agent that read less than FULL_READ_SHARE of the source code is partial.
 *
 * @param {{ findings: object[] }} staticResult
 * @param {{ status?: 'pass' | 'warn' | 'fail', summary?: string, findings?: object[], model?: string | null, promptVersion?: string }} llmResult
 * @returns {{ status: 'pass' | 'warn' | 'fail', summary: string, findings: object[], model: string | null, promptVersion: string }}
 */
export function mergeAuditResults(staticResult, llmResult = {}) {
  const staticFindings = staticResult.findings ?? []
  const llmFindings = llmResult.findings ?? []
  const findings = [...staticFindings, ...llmFindings]
  const staticStatus = staticFindings.some((item) => item.severity === 'critical') ? 'fail' : 'pass'
  const coverage = llmResult.coverage
  const isPartial =
    coverage !== undefined &&
    coverage !== null &&
    coverage.charsTotal > 0 &&
    coverage.charsRead / coverage.charsTotal < FULL_READ_SHARE
  const status = [
    staticStatus,
    statusFromFindings(llmFindings),
    llmResult.status ?? 'pass',
    isPartial ? 'partial' : 'pass',
  ].reduce(maxStatus)
  return {
    status,
    summary: llmResult.summary || DEFAULT_SUMMARIES[status],
    findings,
    model: llmResult.model ?? null,
    promptVersion: llmResult.promptVersion ?? PROMPT_VERSION,
  }
}
