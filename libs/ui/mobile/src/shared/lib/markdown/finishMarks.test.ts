import { describe, expect, it } from 'vitest'
import { finishMarks } from './finishMarks'

describe('the marks at the end of arriving Markdown', () => {
  it.each([
    ['**Support', '**Support**'],
    ['- **Support ro', '- **Support ro**'],
    ['*one', '*one*'],
    ['~~old', '~~old~~'],
    ['**Support *rota', '**Support *rota***'],
    ['Run `make te', 'Run `make te`'],
    ['重要**注意', '重要**注意**'],
  ])('closes the mark of %j', (text, finished) => {
    expect(finishMarks(text)).toBe(finished)
  })

  it.each([
    ['Three **', 'Three '],
    ['Three *', 'Three '],
    ['Run `', 'Run '],
    ['Run ``', 'Run '],
    ['**[', ''],
    ['A line\\', 'A line'],
  ])('hides the mark of %j until text follows it', (text, finished) => {
    expect(finishMarks(text)).toBe(finished)
  })

  it('closes a mark whose closing mark has arrived in part', () => {
    expect(finishMarks('**Support*')).toBe('**Support**')
    expect(finishMarks('``a`')).toBe('``a``')
  })

  it('closes a mark before the space at the end', () => {
    expect(finishMarks('**Support ')).toBe('**Support** ')
  })

  it.each([
    ['See [Seeds', 'See Seeds'],
    ['See [Seeds]', 'See Seeds'],
    ['See [Seeds](numen:Se', 'See Seeds'],
    ['See [[Launch che', 'See Launch che'],
    ['See [[Seeds.md|Seed list]', 'See Seed list'],
    ['See **[Seeds](numen:Se', 'See **Seeds**'],
    ['See ![A bed](beds', 'See A bed'],
  ])('shows the words of the unfinished link of %j', (text, finished) => {
    expect(finishMarks(text)).toBe(finished)
  })

  it.each([
    '**Support**: not started',
    '***Both** and one*',
    '* a list item',
    '2 * 3 and snake_case and 2*3',
    'An escaped \\*star',
    'See [[Seeds]] and [Beds](numen:Beds.md)',
    'Call `a * b` and ``c ` d``',
    '```\n**not a mark',
    '**An unclosed mark\n\nThe next paragraph',
    'About ~5 days',
    'A line\n\n',
  ])('leaves %j as it is', (text) => {
    expect(finishMarks(text)).toBe(text)
  })
})
