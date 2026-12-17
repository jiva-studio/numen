/**
 * The phones a story is looked at on, by their CSS size. The layout is fluid;
 * these are presets. The narrow Android proves that nothing breaks narrow.
 */
export const PHONES = {
  pixel10ProXl: {
    name: 'Pixel 10 Pro XL',
    styles: { width: '448px', height: '997px' },
    type: 'mobile',
  },
  galaxyS26Ultra: {
    name: 'Galaxy S26 Ultra',
    styles: { width: '412px', height: '891px' },
    type: 'mobile',
  },
  iphone18ProMax: {
    name: 'iPhone 18 Pro Max',
    styles: { width: '440px', height: '956px' },
    type: 'mobile',
  },
  iphone18Pro: {
    name: 'iPhone 18 Pro',
    styles: { width: '402px', height: '874px' },
    type: 'mobile',
  },
  narrowAndroid: {
    name: 'Narrow Android',
    styles: { width: '360px', height: '800px' },
    type: 'mobile',
  },
} as const

/** The phone a story opens on. */
export const DEFAULT_PHONE = { value: 'pixel10ProXl', isRotated: false } as const
