import { afterEach, describe, expect, it } from 'vitest'
import { setLanguage } from '@numen/ui'
import { getModelReceiver } from './modelReceiver'

const SERVICE = 'test.compute.service'
const createModel = (value: string, title = 'Numen Compute · Model') => ({ value, title })

afterEach(() => setLanguage('en'))

describe('the company the chats and the notes go to', () => {
  it.each([
    ['google/gemini-3-flash', 'Google via OpenRouter'],
    ['openai/gpt-6', 'OpenAI via OpenRouter'],
    ['anthropic/claude-haiku', 'Anthropic via OpenRouter'],
    ['x-ai/grok-5', 'xAI via OpenRouter'],
  ])('is the company of the model %s', (id, receiver) => {
    expect(getModelReceiver(SERVICE, createModel(`${SERVICE}/agent|${id}`))).toBe(receiver)
  })

  it('is Google while no model is known', () => {
    expect(getModelReceiver(SERVICE, undefined)).toBe('Google via OpenRouter')
  })

  it('is the connection of the person without OpenRouter', () => {
    const own = createModel('org.example.own/home|qwen/qwen-3', 'llm.example.com · Qwen 3')
    expect(getModelReceiver(SERVICE, own)).toBe('llm.example.com')
  })

  it('is named in Russian', () => {
    setLanguage('ru')
    expect(getModelReceiver(SERVICE, undefined)).toBe('Google через OpenRouter')
  })
})
