import { t } from '@/shared/lib/t'

/**
 * A model of the agent: `value` is the id of its connection and its own id, `<company>/<model>` at OpenRouter, with a
 * bar between them, and `title` is the name of the connection and its own with a dot between them.
 */
export interface ChosenModel {
  readonly value: string
  readonly title: string
}

const DEFAULT_COMPANY = 'google'

/** The names of the companies whose id at OpenRouter is not their name in lower case. */
const COMPANIES: Readonly<Record<string, string>> = {
  ai21: 'AI21',
  deepseek: 'DeepSeek',
  'meta-llama': 'Meta',
  minimax: 'MiniMax',
  mistralai: 'Mistral AI',
  moonshotai: 'Moonshot AI',
  nvidia: 'NVIDIA',
  openai: 'OpenAI',
  'x-ai': 'xAI',
  'z-ai': 'Z.ai',
}

const getCompanyName = (id: string): string =>
  COMPANIES[id] ?? id.charAt(0).toUpperCase() + id.slice(1)

/**
 * Names the company that receives what is sent to the model: the one of the model through OpenRouter for a connection
 * of `computeService`, and the name of the connection for another one.
 */
export function getModelReceiver(computeService: string, model: ChosenModel | undefined): string {
  const [connection = '', id = ''] = model?.value.split('|') ?? []
  if (model && !connection.startsWith(computeService)) return model.title.split(' · ')[0] ?? ''
  const company = (id.includes('/') && id.split('/')[0]) || DEFAULT_COMPANY
  return t('aiPermission.viaOpenRouter', { company: getCompanyName(company) })
}
