import { writeStorageValue } from './storage'

function toggleTheme(): void {
  const current = document.documentElement.getAttribute('data-theme') || 'light'
  const next = current === 'light' ? 'dark' : 'light'
  document.documentElement.setAttribute('data-theme', next)
  writeStorageValue('numen-theme', next)
}

function setProductsMenuOpen(isOpen: boolean): void {
  document.getElementById('products-menu')?.toggleAttribute('hidden', !isOpen)
  document.getElementById('products-btn')?.setAttribute('aria-expanded', String(isOpen))
}

function bindProductsMenu(): void {
  const button = document.getElementById('products-btn')
  const menu = document.getElementById('products-menu')
  if (!button || !menu) return
  button.addEventListener('click', (event) => {
    event.stopPropagation()
    setProductsMenuOpen(menu.hasAttribute('hidden'))
  })
  document.addEventListener('click', (event) => {
    if (event.target instanceof Node && !menu.contains(event.target)) setProductsMenuOpen(false)
  })
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || menu.hasAttribute('hidden')) return
    setProductsMenuOpen(false)
    button.focus()
  })
}

function setMobileMenuOpen(isOpen: boolean): void {
  document.getElementById('mobile-nav')?.toggleAttribute('hidden', !isOpen)
  document.getElementById('menu-toggle')?.setAttribute('aria-expanded', String(isOpen))
}

function bindMobileMenu(): void {
  const button = document.getElementById('menu-toggle')
  const menu = document.getElementById('mobile-nav')
  if (!button || !menu) return
  button.addEventListener('click', (event) => {
    event.stopPropagation()
    setMobileMenuOpen(menu.hasAttribute('hidden'))
  })
  menu.addEventListener('click', (event) => {
    if (event.target instanceof Element && event.target.closest('a')) setMobileMenuOpen(false)
  })
  document.addEventListener('click', (event) => {
    if (event.target instanceof Node && !menu.contains(event.target)) setMobileMenuOpen(false)
  })
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || menu.hasAttribute('hidden')) return
    setMobileMenuOpen(false)
    button.focus()
  })
}

/** Wires the theme toggle, the products menu and the mobile menu. */
export function initSiteControls(): void {
  document.getElementById('theme-toggle')?.addEventListener('click', toggleTheme)
  bindProductsMenu()
  bindMobileMenu()
}
