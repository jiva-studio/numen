import { describe, expect, it, vi } from 'vitest'
import type { BufferCardModel } from '../../../lib/tabs'
import { createCardModelTabActions } from './cardModelTabActions'

const create = () => {
  let cardModel: BufferCardModel = {
    fields: ['Height', 'Life span'],
    preamble: '',
    templates: [
      { id: 'f1', name: 'Recognise', preamble: '', front: '{{Height}}', back: '{{Height}}' },
      { id: 'f2', name: 'Name it', preamble: '', front: '{{Life span}}?', back: '{{Height}}' },
    ],
    tail: '',
  }
  const updateCardModel = vi.fn((next: BufferCardModel) => {
    cardModel = next
  })
  const renameField = vi.fn()
  const actions = createCardModelTabActions({
    getCardModel: () => cardModel,
    updateCardModel,
    renameField,
  })
  return {
    actions,
    updateCardModel,
    renameField,
    getFields: () => cardModel.fields,
    getTemplates: () => cardModel.templates,
    getTemplateNames: () => cardModel.templates.map((template) => template.name),
  }
}

describe('what a gesture makes of the card model', () => {
  it('adds a field at the end', () => {
    const { actions, getFields } = create()

    actions.fields.addField('Weight')

    expect(getFields()).toStrictEqual(['Height', 'Life span', 'Weight'])
  })

  it('asks the vault to rename a field, and changes nothing itself', () => {
    const { actions, renameField, updateCardModel } = create()

    actions.fields.renameField('Height', 'Shoulder')

    expect(renameField).toHaveBeenCalledExactlyOnceWith('Height', 'Shoulder')
    expect(updateCardModel).not.toHaveBeenCalled()
  })

  it('removes a field', () => {
    const { actions, getFields } = create()

    actions.fields.removeField('Life span')

    expect(getFields()).toStrictEqual(['Height'])
  })

  it('moves a field before another', () => {
    const { actions, getFields } = create()
    actions.fields.addField('Weight')

    actions.fields.moveField('Weight', 'Life span')

    expect(getFields()).toStrictEqual(['Height', 'Weight', 'Life span'])
  })

  it('adds a template at the end', () => {
    const { actions, getTemplateNames } = create()

    actions.templates.addTemplate('Spot it')

    expect(getTemplateNames()).toStrictEqual(['Recognise', 'Name it', 'Spot it'])
  })

  it('renames a template', () => {
    const { actions, getTemplateNames } = create()

    actions.templates.renameTemplate('f1', 'Spot it')

    expect(getTemplateNames()).toStrictEqual(['Spot it', 'Name it'])
  })

  it('removes a template', () => {
    const { actions, getTemplateNames } = create()

    actions.templates.removeTemplate('f1')

    expect(getTemplateNames()).toStrictEqual(['Name it'])
  })

  it('moves a template to the end', () => {
    const { actions, getTemplateNames } = create()

    actions.templates.moveTemplate('f1', null)

    expect(getTemplateNames()).toStrictEqual(['Name it', 'Recognise'])
  })

  it('writes one half of a template', () => {
    const { actions, getTemplates } = create()

    actions.templates.writeTemplateHalf('f1', 'back', 'changed')

    expect(getTemplates()[0]).toMatchObject({ front: '{{Height}}', back: 'changed' })
  })
})
