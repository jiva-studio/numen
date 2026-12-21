/** The life of the made-up notebook vault: its top note, goals, journal, reading, travel, ideas and recipes. */
import { createFile, createNote, type Entry } from './entries'

export const LIFE: readonly Entry[] = [
  createNote(
    'Home.md',
    [
      '# Home',
      'Where everything starts.',
      '- [[Work]]',
      '- [[2027 goals]]',
      '- [[Reading list]]',
      '- [[Lisbon in April]]',
      '- [[Weeknight dinners]]',
    ],
    {
      children: [
        'Work.md',
        'Journal/2027 goals.md',
        'Reading/Reading list.md',
        'Travel/Lisbon in April.md',
        'Recipes/Weeknight dinners.md',
      ],
    },
  ),
  createNote(
    'Journal/2027 goals.md',
    [
      '# 2027 goals',
      '- Ship [[Atlas]] to the field teams by March',
      '- Finish the [[Kitchen renovation]] before summer',
      '- Hold a conversation in Portuguese, see [[Learn Portuguese]]',
      '- Read twenty books, see [[Reading list]]',
    ],
    {
      tags: ['goals', 'planning'],
      children: ['Projects/Atlas.md'],
      labels: { 'Projects/Atlas.md': 'goal 1' },
    },
  ),
  createNote(
    'Journal/2027-01-14.md',
    [
      '# 2027-01-14',
      'Long day. The field interviews changed my mind about conflicts: surveyors do not want to choose, they want to trust the map.',
      'Anna was right about the offline badge. Wrote it up in [[Atlas decisions]].',
      'Dal for dinner, the [[Red lentil dal]] with extra lime.',
    ],
    { tags: ['journal'] },
  ),
  createNote(
    'Journal/2027-01-10.md',
    [
      '# 2027-01-10',
      'Booked the flights for [[Lisbon in April]]. Tomás says the jacarandas are out by then.',
      'Finished the chapter on feedback loops in [[Thinking in Systems]].',
    ],
    { tags: ['journal'] },
  ),
  createNote(
    'Projects/Kitchen renovation.md',
    [
      '# Kitchen renovation',
      'New worktop and open shelves; the cabinets stay.',
      '- Oak worktop, quote from the joiner by end of January',
      '- Electrician for the two new sockets',
      '- Budget: 6,000 euros',
    ],
    { tags: ['project/kitchen', 'home'] },
  ),
  createNote(
    'Reading/Reading list.md',
    [
      '# Reading list',
      '## Now',
      '- [[Thinking in Systems]], Donella Meadows',
      '## Done this year',
      '- [[The Design of Everyday Things]], Don Norman',
      '## Next',
      '- The Making of a Manager, Julie Zhuo',
      '- A Pattern Language, Christopher Alexander',
    ],
    {
      tags: ['reading'],
      children: ['Reading/The Design of Everyday Things.md', 'Reading/Thinking in Systems.md'],
    },
  ),
  createNote(
    'Reading/The Design of Everyday Things.md',
    [
      '# The Design of Everyday Things',
      'Don Norman, revised edition. Read it for the [[Atlas]] onboarding; Anna recommended it.',
      '## Ideas to keep',
      '- Affordances are what a thing lets you do; signifiers show where to act',
      '- Two gulfs: how do I do this, and did it work? Our old sync icon failed the second one',
      '- An error is a design problem first, not the fault of the person',
      '- Knowledge in the world beats knowledge in the head: put the state on the screen',
      '## Quote',
      '“Two of the most important characteristics of good design are discoverability and understanding.”',
      '## For Atlas',
      '- Show the saved areas on the map itself, see [[Offline sync design]]',
      '- Ask [[Anna Weber]] about a signifier for areas without tiles',
    ],
    { tags: ['reading', 'books/design'] },
  ),
  createNote(
    'Reading/Thinking in Systems.md',
    [
      '# Thinking in Systems',
      'Donella Meadows. Stocks, flows and the loops between them.',
      '- A stock changes only through its flows; look at the flows first',
      '- Delays in a feedback loop cause oscillation',
      '- The sync queue of Atlas is a stock: edits in, merges out',
    ],
    { tags: ['reading', 'books/systems'] },
  ),
  createNote(
    'Travel/Lisbon in April.md',
    [
      '# Lisbon in April',
      'Five days, 17 to 21 April, with Mark. Staying in Alfama.',
      '## Plan',
      '- Day 1: walk Alfama up to the castle, dinner with Tomás',
      '- Day 2: train to Sintra, Pena in the morning before the crowds',
      '- Day 3: Belém and the tile museum',
      '- Day 4: ferry to Cacilhas, fish lunch by the river',
      '## Before we go',
      '- Book the Sintra tickets online',
      '- Practise ordering in Portuguese, see [[Learn Portuguese]]',
    ],
    { tags: ['travel'], children: ['Travel/alfama.jpg'] },
  ),
  createFile('Travel/alfama.jpg', 'image', { isAbsent: true }),
  createNote(
    'Ideas/Learn Portuguese.md',
    [
      '# Learn Portuguese',
      'Twenty minutes a day until Lisbon.',
      '- European Portuguese, not Brazilian',
      '- A call with Tomás every Sunday',
    ],
    { tags: ['learning'] },
  ),
  createNote(
    'Ideas/Saved areas on the map.md',
    [
      '# Saved areas on the map',
      'Shade the parts of the map that are on the phone, like a hiking app does. From the [[Field interviews]].',
    ],
    { tags: ['idea'] },
  ),
  createNote(
    'Recipes/Weeknight dinners.md',
    ['# Weeknight dinners', 'Half an hour or less.', '- [[Red lentil dal]]', '- [[Shakshuka]]'],
    {
      tags: ['recipe'],
      children: ['Recipes/Red lentil dal.md', 'Recipes/Shakshuka.md'],
    },
  ),
  createNote(
    'Recipes/Red lentil dal.md',
    [
      '# Red lentil dal',
      'Serves 4, 30 minutes.',
      '- 250 g red lentils, rinsed',
      '- 1 onion, 3 cloves garlic, a thumb of ginger',
      '- 1 tsp each of cumin, turmeric and garam masala',
      '- 400 ml coconut milk, a lime',
      'Fry the onion, then the spices. Add the lentils and a litre of water, simmer 20 minutes, stir in the coconut milk and the lime.',
    ],
    { tags: ['recipe', 'vegetarian'] },
  ),
  createNote(
    'Recipes/Shakshuka.md',
    [
      '# Shakshuka',
      'Serves 2. Peppers, tomatoes and eggs in one pan.',
      '- Two peppers, an onion, a tin of tomatoes, four eggs',
      '- Harissa, cumin and smoked paprika',
      'Soften the peppers, add the tomatoes and spices, then crack the eggs in and cover for 6 minutes.',
    ],
    { tags: ['recipe', 'vegetarian'] },
  ),
]
