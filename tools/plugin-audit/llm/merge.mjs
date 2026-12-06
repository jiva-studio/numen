/**
 * Merges Layer 1 and Layer 2 findings. A Layer 1 critical finding fails the audit whatever the
 * agent answers. A Layer 1 warning only points the agent at code to read: an exec call is what a
 * wrapper of a command-line tool does, so the agent's verdict and its own findings set the status.
 */
import { PROMPT_VERSION } from './prompt.mjs'

const DEFAULT_SUMMARIES = {
  fail: 'Static analysis detected critical security issues.',
  warn: 'Static analysis flagged items requiring review.',
  pass: 'No security issues detected.',
}

const STATUS_RANK = { pass: 0, warn: 1, fail: 2 }

const maxStatus = (a, b) => (STATUS_RANK[a] >= STATUS_RANK[b] ? a : b)

const statusFromFindings = (findings) => {
  if (findings.some((item) => item.severity === 'critical')) return 'fail'
  if (findings.some((item) => item.severity === 'warning')) return 'warn'
  return 'pass'
}

/**
 * Merges Layer 1 static findings and Layer 2 LLM results. The status is the agent's, raised to
 * the most severe of its findings, and fail when Layer 1 found anything critical.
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
  const status = [staticStatus, statusFromFindings(llmFindings), llmResult.status ?? 'pass'].reduce(
    maxStatus,
  )
  return {
    status,
    summary: llmResult.summary || DEFAULT_SUMMARIES[status],
    findings,
    model: llmResult.model ?? null,
    promptVersion: llmResult.promptVersion ?? PROMPT_VERSION,
  }
}
