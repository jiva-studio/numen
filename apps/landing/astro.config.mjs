import { resolve } from 'node:path'
import { defineConfig } from 'astro/config'
import rehypeRaw from 'rehype-raw'
import rehypeSanitize, { defaultSchema } from 'rehype-sanitize'
import seller from './seller.json' with { type: 'json' }
import { rehypeBlogShots } from './src/plugins/rehype-blog-shots.mjs'
import { rehypeSvgRefs } from './src/plugins/rehype-svg-refs.mjs'
import { remarkSeller } from './src/plugins/remark-seller.mjs'

const root = resolve(import.meta.dirname, '../..')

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
  'markerEnd',
  'markerStart',
]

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

/**
 * Static output: the whole site is files, and the page has nothing to ask a
 * server at the moment it is read.
 *
 * `site` is where those files are published, and canonical URLs are built
 * from it.
 *
 * Markdown is sanitized because the plugin catalog renders the READMEs and
 * release notes of plugins published outside this repository.
 */
export default defineConfig({
  site: 'https://numen.md',
  markdown: {
    remarkPlugins: [remarkSeller(seller)],
    rehypePlugins: [rehypeRaw, [rehypeSanitize, sanitizeSchema], rehypeSvgRefs, rehypeBlogShots],
  },
  vite: {
    resolve: {
      alias: {
        '@numen/ui/styles.css': resolve(root, 'libs/ui/components/dist/numen-ui.css'),
      },
    },
  },
})
