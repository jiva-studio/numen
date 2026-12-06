/**
 * Merges Layer 1 and Layer 2 findings. Layer 1 has veto power: an LLM response can never
 * downgrade a Layer 1 critical finding.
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
 * Merges Layer 1 static findings and Layer 2 LLM results with Layer 1 veto power. The status is
 * never lower than the most severe finding of either layer.
 *
 * @param {{ findings: object[] }} staticResult
 * @param {{ status?: 'pass' | 'warn' | 'fail', summary?: string, findings?: object[], model?: string | null, promptVersion?: string }} llmResult
 * @returns {{ status: 'pass' | 'warn' | 'fail', summary: string, findings: object[], model: string | null, promptVersion: string }}
 */
export function mergeAuditResults(staticResult, llmResult = {}) {
  const findings = [...(staticResult.findings ?? []), ...(llmResult.findings ?? [])]
  const status = maxStatus(statusFromFindings(findings), llmResult.status ?? 'pass')
  return {
    status,
    summary: llmResult.summary || DEFAULT_SUMMARIES[status],
    findings,
    model: llmResult.model ?? null,
    promptVersion: llmResult.promptVersion ?? PROMPT_VERSION,
  }
}
