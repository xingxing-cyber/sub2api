// Always pair this document with sandbox="allow-scripts" (without
// allow-same-origin). Inline animation runs in the frame, never in the app.
export function pelicanHTMLDocument(html: string): string {
  // srcdoc inherits the page's CSP; its own policy cannot relax the parent's.
  // Read the property, not getAttribute(): browsers hide nonce attributes.
  const nonce = Array.from(document.querySelectorAll<HTMLScriptElement>('script[nonce]'))
    .map(script => script.nonce)
    .find(value => typeof value === 'string' && /^[A-Za-z0-9+/_-]+={0,2}$/.test(value))
  const scriptPolicy = nonce ? `'nonce-${nonce}'` : "'unsafe-inline'"
  const policy = `default-src 'none'; script-src ${scriptPolicy}; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'`
  const meta = `<meta http-equiv="Content-Security-Policy" content="${policy}">`
  if (nonce) {
    const artwork = new DOMParser().parseFromString(html, 'text/html')
    for (const script of artwork.querySelectorAll('script')) {
      // A nonce also authorizes external scripts, so never grant it to those.
      if (Array.from(script.attributes).some(attr => ['src', 'href'].includes(attr.localName.toLowerCase()))) script.remove()
      else script.setAttribute('nonce', nonce)
    }
    // Only serialize the isolated document; never mount its scripts in the app.
    return `<!DOCTYPE html>${meta}${artwork.documentElement.outerHTML}`
  }
  // Place the policy before any content, including documents from older APIs.
  return `<!DOCTYPE html>${meta}${html}`
}
