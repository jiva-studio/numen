/**
 * Merges Layer 1 and Layer 2 findings. A Layer 1 critical finding fails the audit whatever the
 * agent answers. A Layer 1 warning only points the agent at code to read: an exec call is what a
 * wrapper of a command-line tool does, so the agent's verdict and its own findings set the status.
 * The agent judges each Layer 1 finding: one it finds benign becomes a note with its reason, one
 * it finds harmful keeps its severity and raises the status to warn. A critical finding, and text
 * addressed to the auditor, keep their severity whatever the agent says.
 */
import { PROMPT_VERSION } from './prompt.mjs'

const DEFAULT_SUMMARIES = {
  fail: 'Static analysis detected critical security issues.',
  warn: 'Static analysis flagged items requiring review.',
  pass: 'No security issues detected.',
}

const STATUS_RANK = { pass: 0, warn: 1, fail: 2 }

/** Rules whose findings the agent cannot turn into notes: the text may be written to it. */
const BINDING_RULES = new Set(['auditor-injection'])

const applyVerdict = ({ id: _id, ...finding }, verdict) => {
  if (!verdict) return finding
  if (verdict.verdict === 'harmful') return { ...finding, explanation: verdict.reason }
  if (finding.severity === 'critical' || BINDING_RULES.has(finding.rule)) return finding
  return {
    ...finding,
    severity: 'info',
    staticSeverity: finding.severity,
    explanation: verdict.reason,
  }
}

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
 * @param {{ status?: 'pass' | 'warn' | 'fail', summary?: string, findings?: object[], staticVerdicts?: { id: string, verdict: 'benign' | 'harmful', reason: string }[], model?: string | null, promptVersion?: string }} llmResult
 * @returns {{ status: 'pass' | 'warn' | 'fail', summary: string, findings: object[], model: string | null, promptVersion: string }}
 */
export function mergeAuditResults(staticResult, llmResult = {}) {
  const verdicts = new Map((llmResult.staticVerdicts ?? []).map((verdict) => [verdict.id, verdict]))
  const rawStatic = staticResult.findings ?? []
  const staticFindings = rawStatic.map((finding) => applyVerdict(finding, verdicts.get(finding.id)))
  const llmFindings = llmResult.findings ?? []
  const findings = [...staticFindings, ...llmFindings]
  const staticStatus = rawStatic.some((item) => item.severity === 'critical')
    ? 'fail'
    : rawStatic.some((item) => verdicts.get(item.id)?.verdict === 'harmful')
      ? 'warn'
      : 'pass'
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
