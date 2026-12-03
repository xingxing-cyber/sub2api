import { afterEach, describe, expect, it } from 'vitest'
import { pelicanHTMLDocument } from '../pelicanArtwork'

let hostScript: HTMLScriptElement | undefined
afterEach(() => { hostScript?.remove(); hostScript = undefined })

describe('pelican artwork CSP', () => {
  it('keeps inline animation when development has no page nonce', () => {
    const source = '<html><body><svg></svg><script>window.animation=1</script></body></html>'
    const result = pelicanHTMLDocument(source)
    expect(result).toContain("script-src 'unsafe-inline'")
    expect(result).toContain(source)
    expect(result).toContain("connect-src 'none'")
  })

  it('authorizes inline scripts with the page nonce without executing in the parent', () => {
    hostScript = document.createElement('script')
    hostScript.nonce = 'page+Nonce/123=='
    document.head.append(hostScript)
    // Emulate the browser's nonce-hiding behavior.
    Object.defineProperty(hostScript, 'nonce', { value: 'page+Nonce/123==' })
    hostScript.setAttribute('nonce', '')
    const result = pelicanHTMLDocument('<html><body><svg></svg><script nonce="old">window.animation=1</script></body></html>')
    const parsed = new DOMParser().parseFromString(result, 'text/html')
    expect(result).toContain("script-src 'nonce-page+Nonce/123=='")
    expect(parsed.querySelector('script')?.getAttribute('nonce')).toBe('page+Nonce/123==')
    expect(parsed.querySelector('script')?.textContent).toBe('window.animation=1')
    expect((window as Window & { animation?: number }).animation).toBeUndefined()
    expect(result).toContain("connect-src 'none'")
    expect(result).toContain("frame-src 'none'")
    expect(result).not.toContain("script-src 'unsafe-inline'")
  })

  it('never grants the page nonce to an external script', () => {
    hostScript = document.createElement('script')
    hostScript.nonce = 'page-nonce'
    document.head.append(hostScript)
    const result = pelicanHTMLDocument('<html><body><script src="https://example.com/untrusted.js"></script><svg><script href="https://example.com/external-svg.js"></script><script xlink:href="https://example.com/xlink.js"></script></svg><script>void 0</script></body></html>')
    const scripts = new DOMParser().parseFromString(result, 'text/html').querySelectorAll('script')
    expect(scripts).toHaveLength(1)
    expect(scripts[0]?.hasAttribute('src')).toBe(false)
    expect(scripts[0]?.getAttribute('nonce')).toBe('page-nonce')
  })
})
