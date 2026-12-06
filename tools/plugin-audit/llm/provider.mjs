/**
 * HTTP LLM provider abstraction supporting OpenAI-compatible and Anthropic Messages APIs.
 * Configured via NUMEN_AUDIT_LLM_URL, NUMEN_AUDIT_LLM_API_KEY, and NUMEN_AUDIT_LLM_MODEL.
 * Returns null when no API key is configured so Layer 2 skips cleanly.
 */

const DEFAULT_OPENAI_URL = 'https://api.openai.com/v1/chat/completions'
const DEFAULT_MODEL = 'gpt-4o-mini'

const isAnthropicEndpoint = (rawUrl) => {
  try {
    const parsed = new URL(rawUrl)
    const host = parsed.hostname.toLowerCase()
    return (
      host === 'anthropic.com' ||
      host.endsWith('.anthropic.com') ||
      parsed.pathname.endsWith('/v1/messages')
    )
  } catch {
    return false
  }
}

/**
 * Creates an LLM provider from environment variables, or returns null when NUMEN_AUDIT_LLM_API_KEY is unset.
 *
 * @param {Record<string, string | undefined>} [env]
 * @param {typeof fetch} [fetcher]
 * @returns {{ model: string, complete: (input: { system: string, user: string }) => Promise<string> } | null}
 */
export function createLlmProvider(env = process.env, fetcher = fetch) {
  const apiKey = env.NUMEN_AUDIT_LLM_API_KEY?.trim()
  if (!apiKey) return null
  const url = env.NUMEN_AUDIT_LLM_URL?.trim() || DEFAULT_OPENAI_URL
  const model = env.NUMEN_AUDIT_LLM_MODEL?.trim() || DEFAULT_MODEL

  const complete = async ({ system, user }) => {
    if (isAnthropicEndpoint(url)) {
      const response = await fetcher(url, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
          'x-api-key': apiKey,
          'anthropic-version': '2023-06-01',
        },
        body: JSON.stringify({
          model,
          max_tokens: 2048,
          system,
          messages: [{ role: 'user', content: user }],
        }),
      })
      if (!response.ok) throw new Error(`LLM request failed with HTTP ${response.status}`)
      const body = await response.json()
      const text = body?.content?.find((block) => block?.type === 'text')?.text
      if (typeof text !== 'string') throw new Error('Anthropic response missing text content')
      return text
    }

    const response = await fetcher(url, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${apiKey}`,
      },
      body: JSON.stringify({
        model,
        temperature: 0,
        response_format: { type: 'json_object' },
        messages: [
          { role: 'system', content: system },
          { role: 'user', content: user },
        ],
      }),
    })
    if (!response.ok) throw new Error(`LLM request failed with HTTP ${response.status}`)
    const body = await response.json()
    const text = body?.choices?.[0]?.message?.content
    if (typeof text !== 'string')
      throw new Error('OpenAI-compatible response missing message content')
    return text
  }

  return { model, complete }
}
