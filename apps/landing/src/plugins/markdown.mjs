/**
 * The rehype plugins every Markdown page of the site is rendered with: raw
 * HTML is parsed, sanitized to the elements below, the SVG references are
 * pointed at the ids the sanitizer prefixed, and links to pages of the site
 * end in a slash.
 */
import rehypeRaw from 'rehype-raw'
import rehypeSanitize, { defaultSchema } from 'rehype-sanitize'
import { rehypeBlogShots } from './rehype-blog-shots.mjs'
import { rehypePageLinks } from './rehype-page-links.mjs'
import { rehypeSvgRefs } from './rehype-svg-refs.mjs'

const svgPresentationAttrs = [
  'id',
  'className',
  'role',
  'ariaLabel',
  'ariaHidden',
  'fill',
  'fillOpacity',
  'stroke',
  'strokeWidth',
  'strokeDasharray',
  'strokeLinecap',
  'strokeLinejoin',
  'strokeOpacity',
  'opacity',
  'transform',
  'clipPath',
  'markerEnd',
  'markerStart',
]

const gradientAttrs = ['id', 'href', 'gradientUnits', 'gradientTransform', 'spreadMethod']

const sanitizeSchema = {
  ...defaultSchema,
  tagNames: [
    ...(defaultSchema.tagNames ?? []),
    'figure',
    'figcaption',
    'svg',
    'g',
    'defs',
    'pattern',
    'marker',
    'linearGradient',
    'radialGradient',
    'stop',
    'clipPath',
    'line',
    'rect',
    'circle',
    'ellipse',
    'path',
    'polygon',
    'polyline',
    'text',
    'tspan',
  ],
  attributes: {
    ...defaultSchema.attributes,
    figure: ['className'],
    figcaption: ['className'],
    svg: [...svgPresentationAttrs, 'viewBox', 'width', 'height', 'preserveAspectRatio'],
    g: [...svgPresentationAttrs],
    defs: [],
    pattern: ['id', 'width', 'height', 'patternUnits', 'patternTransform'],
    marker: ['id', 'viewBox', 'refX', 'refY', 'markerWidth', 'markerHeight', 'orient'],
    linearGradient: [...gradientAttrs, 'x1', 'y1', 'x2', 'y2'],
    radialGradient: [...gradientAttrs, 'cx', 'cy', 'r', 'fx', 'fy', 'fr'],
    stop: ['offset', 'stopColor', 'stopOpacity'],
    clipPath: ['id', 'clipPathUnits'],
    line: [...svgPresentationAttrs, 'x1', 'y1', 'x2', 'y2'],
    rect: [...svgPresentationAttrs, 'x', 'y', 'width', 'height', 'rx', 'ry'],
    circle: [...svgPresentationAttrs, 'cx', 'cy', 'r'],
    ellipse: [...svgPresentationAttrs, 'cx', 'cy', 'rx', 'ry'],
    path: [...svgPresentationAttrs, 'd'],
    polygon: [...svgPresentationAttrs, 'points'],
    polyline: [...svgPresentationAttrs, 'points'],
    text: [
      ...svgPresentationAttrs,
      'x',
      'y',
      'dx',
      'dy',
      'textAnchor',
      'dominantBaseline',
      'fontFamily',
      'fontSize',
      'fontWeight',
      'fontStyle',
      'letterSpacing',
    ],
    tspan: [...svgPresentationAttrs, 'x', 'y', 'dx', 'dy'],
  },
}

export const rehypePlugins = [
  rehypeRaw,
  [rehypeSanitize, sanitizeSchema],
  [rehypeSvgRefs, sanitizeSchema.clobberPrefix],
  rehypeBlogShots,
  rehypePageLinks,
]
