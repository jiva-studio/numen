/**
 * Wraps standalone Markdown screenshots (`<p><img ...></p>`) in the same
 * `.window-artifact` chrome that `WindowShot.astro` renders via `landing.css`.
 */
export function rehypeBlogShots() {
  return (tree) => {
    walk(tree)
  }
}

function el(tagName, properties, children = []) {
  return { type: 'element', tagName, properties, children }
}

function isLocalShot(node) {
  if (node?.type !== 'element' || node.tagName !== 'img') return false
  const src = String(node.properties?.src ?? '')
  if (src.includes('window-demo')) return false // the picture has its own title bar
  return src.includes('window-') || src.includes('blog-agent-')
}

function isStandaloneShotParagraph(node) {
  return (
    node?.type === 'element' &&
    node.tagName === 'p' &&
    node.children?.length === 1 &&
    isLocalShot(node.children[0])
  )
}

function buildWindowFigure(img) {
  const title = String(img.properties?.alt ?? '').trim()
  const titleNodes = [el('strong', {}, [{ type: 'text', value: 'numen' }])]
  if (title) {
    titleNodes.push({ type: 'text', value: ` — ${title}` })
  }
  const lights = el('div', { className: ['window-lights'] }, [
    el('span', {}),
    el('span', {}),
    el('span', {}),
  ])
  const titleBar = el('div', { className: ['window-titlebar'], ariaHidden: 'true' }, [
    lights,
    el('div', { className: ['window-titlebar__title'] }, titleNodes),
    el('span', {}),
  ])
  return el('figure', { className: ['window-artifact'] }, [
    titleBar,
    el('div', { className: ['window-crop'] }, [img]),
  ])
}

function walk(parent) {
  if (!Array.isArray(parent?.children)) return
  for (let i = 0; i < parent.children.length; i += 1) {
    const child = parent.children[i]
    if (isStandaloneShotParagraph(child)) {
      parent.children[i] = buildWindowFigure(child.children[0])
      continue
    }
    walk(child)
  }
}
