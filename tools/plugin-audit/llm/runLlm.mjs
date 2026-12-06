/**
 * Runs Layer 2 LLM review and merges Layer 1 + Layer 2 findings.
 * Layer 1 has veto power: an LLM response can never downgrade a Layer 1 critical finding.
 */
import { buildAuditChunks } from './budget.mjs'
import {
  PROMPT_VERSION,
  buildAgentPrompt,
  buildUserPrompt,
  getPromptConfig,
  parseLlmResponse,
} from './prompt.mjs'
import { stripComments } from './strip.mjs'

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
 * @param {{ status?: 'pass' | 'warn' | 'fail', summary?: string, findings?: object[], model?: string | null, exceedsBudget?: boolean }} llmResult
 * @returns {{ status: 'pass' | 'warn' | 'fail', summary: string, findings: object[], model: string | null, promptVersion: string }}
 */
export function mergeAuditResults(staticResult, llmResult = {}) {
  const staticFindings = staticResult.findings ?? []
  const llmFindings = llmResult.findings ?? []
  const findings = [...staticFindings, ...llmFindings]

  let status = maxStatus(statusFromFindings(findings), llmResult.status ?? 'pass')
  if (llmResult.exceedsBudget) status = maxStatus(status, 'warn')

  let summary = llmResult.summary
  if (!summary) {
    if (status === 'fail') {
      summary = 'Static analysis detected critical security issues.'
    } else if (llmResult.exceedsBudget) {
      summary = 'Source exceeds automated audit budget.'
    } else if (status === 'warn') {
      summary = 'Static analysis flagged items requiring review.'
    } else {
      summary = 'No security issues detected.'
    }
  } else if (llmResult.exceedsBudget && !summary.includes('budget')) {
    summary = `${summary} Exceeds automated audit budget.`
  }

  return {
    status,
    summary,
    findings,
    model: llmResult.model ?? null,
    promptVersion: llmResult.promptVersion ?? PROMPT_VERSION,
  }
}

/**
 * Runs Layer 2 LLM audit over `files` when `provider` is configured, then merges with Layer 1.
 *
 * @param {object} options
 * @param {string} options.pluginId
 * @param {string} options.version
 * @param {'full' | 'diff'} options.mode
 * @param {{ findings: object[], riskyFiles: string[] }} options.staticResult
 * @param {{ path: string, content: string }[]} options.files
 * @param {{ model: string, complete: (input: { system: string, user: string }) => Promise<string> } | null} options.provider
 * @param {{ systemPrompt: string, promptVersion: string }} [options.promptConfig]
 * @param {number} [options.chunkChars]
 * @param {number} [options.maxTotalChars]
 * @returns {Promise<ReturnType<typeof mergeAuditResults>>}
 */
export async function runLlm({
  pluginId,
  version,
  mode,
  staticResult,
  files,
  changedFiles = [],
  provider,
  promptConfig = getPromptConfig(),
  chunkChars,
  maxTotalChars,
}) {
  if (!provider) {
    return mergeAuditResults(staticResult, {
      model: null,
      promptVersion: promptConfig.promptVersion,
    })
  }

  const strippedFiles = files.map((file) => ({
    path: file.path,
    content: stripComments(file.path, file.content),
  }))

  if (typeof provider.reviewFiles === 'function') {
    const user = buildAgentPrompt({
      pluginId,
      version,
      mode,
      staticFindings: staticResult.findings,
      riskyFiles: staticResult.riskyFiles ?? [],
      changedFiles,
      filePaths: strippedFiles.map((file) => file.path),
    })
    const review = await provider.reviewFiles({
      system: promptConfig.systemPrompt,
      user,
      files: strippedFiles,
      mode,
      changedFiles,
    })
    const parsed = parseLlmResponse(review.result)
    return {
      ...mergeAuditResults(staticResult, {
        status: parsed.status,
        summary: parsed.summary,
        findings: parsed.findings,
        model: provider.model,
        promptVersion: promptConfig.promptVersion,
        exceedsBudget: false,
      }),
      coverage: review.coverage,
      maxTurns: review.maxTurns,
    }
  }

  const { chunks, exceedsBudget, omittedFiles } = buildAuditChunks(strippedFiles, {
    riskyFiles: staticResult.riskyFiles,
    chunkChars,
    maxTotalChars,
  })

  const llmFindings = []
  const summaries = []
  let llmStatus = 'pass'

  if (exceedsBudget) {
    llmFindings.push({
      severity: 'warning',
      layer: 'llm',
      rule: 'audit-budget-exceeded',
      file: omittedFiles[0] ?? 'manifest.json',
      line: null,
      message: `Plugin exceeds automated audit budget (${omittedFiles.length} file(s) not sent to LLM).`,
    })
    llmStatus = 'warn'
  }

  for (const chunk of chunks) {
    const user = buildUserPrompt({
      pluginId,
      version,
      mode,
      staticFindings: staticResult.findings,
      files: chunk,
    })
    const raw = await provider.complete({ system: promptConfig.systemPrompt, user })
    const parsed = parseLlmResponse(raw)
    llmStatus = maxStatus(llmStatus, parsed.status)
    summaries.push(parsed.summary)
    llmFindings.push(...parsed.findings)
  }

  return mergeAuditResults(staticResult, {
    status: llmStatus,
    summary: summaries.join(' '),
    findings: llmFindings,
    model: provider.model,
    promptVersion: promptConfig.promptVersion,
    exceedsBudget,
  })
}
