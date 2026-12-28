import { describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import type { ConnectionFieldInfo, RowDraft, RowOptionList } from '@/entities/connection'
import type { Result } from '@numen/result'
import type { ListRowOptions } from './types'
import { t } from '@/shared/lib/t'
import { useRowChoices } from './useRowChoices'

const createField = (overrides: Partial<ConnectionFieldInfo> = {}): ConnectionFieldInfo => ({
  key: 'model',
  type: 'string',
  title: 'Model',
  description: '',
  isRequired: true,
  isAddress: false,
  options: [],
  ...overrides,
})

const createRow = (overrides: Partial<RowDraft> = {}): RowDraft => ({
  key: 'row-1',
  connection: 'conn-1',
  options: {},
  ...overrides,
})

const flush = async () => {
  await nextTick()
  await new Promise((done) => setTimeout(done, 0))
  await nextTick()
}

describe('useRowChoices', () => {
  it('formats dynamic and static enum choices with detail and group rules', async () => {
    const row = ref(createRow())
    const fieldsDef = ref<readonly ConnectionFieldInfo[]>([
      createField({ key: 'model', type: 'string', title: 'Model', optionsFrom: 'models' }),
      createField({
        key: 'mode',
        type: 'enum',
        title: 'Mode',
        isRequired: false,
        options: [{ value: 'fast', title: 'Fast' }],
      }),
    ])
    const listRowOptions = vi.fn<ListRowOptions>(async () => ({
      ok: true,
      value: {
        options: [
          { value: 'gpt-4', title: 'GPT 4', group: 'OpenAI' },
          { value: 'gpt-4o', title: '', group: '' },
          { value: 'same', title: 'same', group: '' },
        ],
        isPartial: false,
      },
    }))

    const scope = effectScope()
    const state = scope.run(() =>
      useRowChoices({
        getRow: () => row.value,
        getRowFields: () => fieldsDef.value,
        getOperations: () => ['chat'],
        getListRowOptions: () => listRowOptions,
      }),
    )!

    // While pending, dynamic required field has empty choices (no placeholder).
    expect(state.fields.value[0]!.choices).toStrictEqual([])
    await flush()

    expect(listRowOptions).toHaveBeenCalledTimes(1)
    expect(listRowOptions).toHaveBeenCalledWith('conn-1', 'model', {}, ['chat'])

    expect(state.fields.value[0]!.choices).toStrictEqual([
      { id: 'gpt-4', text: 'GPT 4', detail: 'gpt-4', group: 'OpenAI' },
      { id: 'gpt-4o', text: 'gpt-4o' },
      { id: 'same', text: 'same' },
    ])
    expect(state.fields.value[1]!.choices).toStrictEqual([
      { id: '', text: t('connectionRows.default') },
      { id: 'fast', text: 'Fast' },
    ])

    scope.stop()
  })

  it('waits when connection is empty or a preceding required field is empty', async () => {
    const row = ref(createRow({ connection: '' }))
    const fieldsDef = ref<readonly ConnectionFieldInfo[]>([
      createField({ key: 'region', title: 'Region', isRequired: true, optionsFrom: 'regions' }),
      createField({ key: 'model', title: 'Model', isRequired: true, optionsFrom: 'models' }),
    ])
    const listRowOptions = vi.fn<ListRowOptions>(async () => ({
      ok: true,
      value: { options: [{ value: 'us', title: 'US', group: '' }], isPartial: false },
    }))

    const scope = effectScope()
    const state = scope.run(() =>
      useRowChoices({
        getRow: () => row.value,
        getRowFields: () => fieldsDef.value,
        getOperations: () => [],
        getListRowOptions: () => listRowOptions,
      }),
    )!

    await flush()
    expect(listRowOptions).not.toHaveBeenCalled()
    expect(state.fields.value[0]!.isDisabled).toBe(true)
    expect(state.fields.value[0]!.problem).toBe('')
    expect(state.fields.value[1]!.isDisabled).toBe(true)

    // Selecting a connection unlocks field 0 while field 1 still waits on required field 0.
    row.value = createRow({ connection: 'conn-1', options: {} })
    await flush()
    expect(listRowOptions).toHaveBeenCalledTimes(1)
    expect(listRowOptions).toHaveBeenLastCalledWith('conn-1', 'region', {}, [])
    expect(state.fields.value[0]!.isDisabled).toBe(false)
    expect(state.fields.value[0]!.problem).toBe('Choose a region')
    expect(state.fields.value[1]!.isDisabled).toBe(true)
    expect(state.fields.value[1]!.problem).toBe('')

    // Filling field 0 unlocks field 1 without re-asking field 0.
    row.value = createRow({ connection: 'conn-1', options: { region: 'us' } })
    await flush()
    expect(listRowOptions).toHaveBeenCalledTimes(2)
    expect(listRowOptions).toHaveBeenLastCalledWith('conn-1', 'model', { region: 'us' }, [])
    expect(state.fields.value[0]!.problem).toBe('')
    expect(state.fields.value[1]!.isDisabled).toBe(false)
    expect(state.fields.value[1]!.problem).toBe('Choose a model')

    // Filling field 1 does not re-ask field 0 or field 1.
    row.value = createRow({ connection: 'conn-1', options: { region: 'us', model: 'm1' } })
    await flush()
    expect(listRowOptions).toHaveBeenCalledTimes(2)

    scope.stop()
  })

  it('computes disabled state for optional/required string and enum fields and skips listing without a lister', async () => {
    const row = ref(createRow())
    const fieldsDef = ref<readonly ConnectionFieldInfo[]>([
      createField({ key: 'optString', type: 'string', isRequired: false, options: [] }),
      createField({ key: 'optEnumEmpty', type: 'enum', isRequired: false, options: [] }),
      createField({
        key: 'optEnumFilled',
        type: 'enum',
        isRequired: false,
        options: [{ value: 'a', title: 'A' }],
      }),
      createField({
        key: 'optDynamicNoLister',
        type: 'enum',
        isRequired: false,
        optionsFrom: 'models',
      }),
      createField({ key: 'reqEnum', type: 'enum', isRequired: true, options: [] }),
    ])

    const scope = effectScope()
    const state = scope.run(() =>
      useRowChoices({
        getRow: () => row.value,
        getRowFields: () => fieldsDef.value,
        getOperations: () => [],
        getListRowOptions: () => undefined,
      }),
    )!

    await flush()
    expect(state.fields.value.map((one) => one.isDisabled)).toStrictEqual([
      false,
      true,
      false,
      true,
      false,
    ])
    expect(state.fields.value[3]!.choices).toStrictEqual([
      { id: '', text: t('connectionRows.default') },
    ])
    scope.stop()
  })

  it('clears the updated field and ignores outdated responses', async () => {
    const row = ref(createRow({ options: { region: 'us' } }))
    const fieldsDef = ref<readonly ConnectionFieldInfo[]>([
      createField({ key: 'region', title: 'Region', isRequired: true, optionsFrom: 'regions' }),
      createField({ key: 'model', title: 'Model', isRequired: true, optionsFrom: 'models' }),
    ])

    const pendingModels: ((result: Result<RowOptionList, string>) => void)[] = []
    const listRowOptions = vi.fn<ListRowOptions>((_conn, fieldKey) => {
      if (fieldKey === 'region') {
        return Promise.resolve({
          ok: true,
          value: { options: [{ value: 'us', title: 'US', group: '' }], isPartial: false },
        })
      }
      return new Promise<Result<RowOptionList, string>>((resolve) => {
        pendingModels.push(resolve)
      })
    })

    const scope = effectScope()
    const state = scope.run(() =>
      useRowChoices({
        getRow: () => row.value,
        getRowFields: () => fieldsDef.value,
        getOperations: () => [],
        getListRowOptions: () => listRowOptions,
      }),
    )!

    await flush()
    expect(state.fields.value[0]!.choices).toStrictEqual([{ id: 'us', text: 'US', detail: 'us' }])

    // Resolve first model request.
    pendingModels[0]!({
      ok: true,
      value: { options: [{ value: 'm1', title: 'M1', group: '' }], isPartial: false },
    })
    await flush()
    expect(state.fields.value[1]!.choices).toStrictEqual([{ id: 'm1', text: 'M1', detail: 'm1' }])

    // Change region -> only model re-asks; region choices remain while model choices clear.
    row.value = createRow({ options: { region: 'eu' } })
    await nextTick()
    expect(state.fields.value[0]!.choices).toStrictEqual([{ id: 'us', text: 'US', detail: 'us' }])
    expect(state.fields.value[1]!.choices).toStrictEqual([])

    // Change region again before request #2 resolves -> request #3 supersedes request #2.
    row.value = createRow({ options: { region: 'ap' } })
    await nextTick()

    // Resolve latest (#3) first, then stale (#2).
    pendingModels[2]!({
      ok: true,
      value: { options: [{ value: 'm3', title: 'M3', group: '' }], isPartial: false },
    })
    await flush()
    expect(state.fields.value[1]!.choices).toStrictEqual([{ id: 'm3', text: 'M3', detail: 'm3' }])

    pendingModels[1]!({
      ok: true,
      value: { options: [{ value: 'm2', title: 'M2', group: '' }], isPartial: false },
    })
    await flush()
    expect(state.fields.value[1]!.choices).toStrictEqual([{ id: 'm3', text: 'M3', detail: 'm3' }])

    scope.stop()
  })

  it('records error results and thrown rejections as field problems with empty options', async () => {
    const row = ref(createRow({ options: { a: 'chosen' } }))
    const fieldsDef = ref<readonly ConnectionFieldInfo[]>([
      createField({ key: 'a', title: 'Alpha', isRequired: true, optionsFrom: 'alpha' }),
      createField({ key: 'b', title: 'Beta', isRequired: false, optionsFrom: 'beta' }),
    ])
    const listRowOptions = vi.fn<ListRowOptions>(async (_conn, key) => {
      if (key === 'a') return { ok: false, error: 'denied' }
      throw new Error('boom')
    })

    const scope = effectScope()
    const state = scope.run(() =>
      useRowChoices({
        getRow: () => row.value,
        getRowFields: () => fieldsDef.value,
        getOperations: () => [],
        getListRowOptions: () => listRowOptions,
      }),
    )!

    await flush()
    expect(state.fields.value[0]!.choices).toStrictEqual([])
    expect(state.fields.value[0]!.problem).toBe(
      t('connectionRows.optionsFailed', { title: 'Alpha', detail: 'denied' }),
    )
    expect(state.fields.value[1]!.choices).toStrictEqual([
      { id: '', text: t('connectionRows.default') },
    ])
    expect(state.fields.value[1]!.problem).toBe(
      t('connectionRows.optionsFailed', {
        title: 'Beta',
        detail: 'Numen is not responding; retrying',
      }),
    )

    scope.stop()
  })

  it('asks again for a list that missed values when the field is opened, and keeps it on show meanwhile', async () => {
    const row = ref(createRow())
    const fieldsDef = ref<readonly ConnectionFieldInfo[]>([
      createField({ key: 'model', type: 'enum', title: 'Model', optionsFrom: 'llm.models' }),
    ])
    const answers: ((result: Result<RowOptionList, string>) => void)[] = []
    const listRowOptions = vi.fn<ListRowOptions>(
      () => new Promise<Result<RowOptionList, string>>((resolve) => answers.push(resolve)),
    )

    const scope = effectScope()
    const state = scope.run(() =>
      useRowChoices({
        getRow: () => row.value,
        getRowFields: () => fieldsDef.value,
        getOperations: () => ['acp.task'],
        getListRowOptions: () => listRowOptions,
      }),
    )!
    await flush()
    expect(state.fields.value[0]!.isAsking).toBe(true)
    answers[0]!({
      ok: true,
      value: {
        options: [{ value: 'c1|chatter', title: 'Local · chatter', group: '' }],
        isPartial: true,
      },
    })
    await flush()

    state.askAgainIfPartial('model')
    await flush()
    expect(listRowOptions).toHaveBeenCalledTimes(2)
    expect(state.fields.value[0]!.choices).toStrictEqual([
      { id: 'c1|chatter', text: 'Local · chatter' },
    ])
    expect(state.fields.value[0]!.isAsking).toBe(true)

    answers[1]!({
      ok: true,
      value: {
        options: [
          { value: 'c1|chatter', title: 'Local · chatter', group: '' },
          { value: 'c2|gemini', title: 'OpenRouter · Gemini', group: '' },
        ],
        isPartial: false,
      },
    })
    await flush()
    expect(state.fields.value[0]!.choices.map((one) => one.id)).toStrictEqual([
      'c1|chatter',
      'c2|gemini',
    ])
    expect(state.fields.value[0]!.isAsking).toBe(false)

    state.askAgainIfPartial('model')
    await flush()
    expect(listRowOptions).toHaveBeenCalledTimes(2)
    scope.stop()
  })
})
