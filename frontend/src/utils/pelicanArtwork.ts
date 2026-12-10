// Pair the animated document with sandbox="allow-scripts" (without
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

// Card previews never execute the artwork's scripts or animation loops.
// Preserve the full layout/styles so the static preview still matches the work.
// Pair with sandbox=""; the full animated document is only used in the dialog.
export function pelicanStaticHTMLDocument(html: string): string {
  const artwork = new DOMParser().parseFromString(html, 'text/html')
  for (const element of artwork.querySelectorAll('script, iframe, frame, object, embed, link, base, audio, video, animate, animateTransform, animateMotion, set, discard')) {
    element.remove()
  }
  for (const meta of artwork.querySelectorAll('meta[http-equiv]')) meta.remove()
  const policy = artwork.createElement('meta')
  policy.httpEquiv = 'Content-Security-Policy'
  policy.content = "default-src 'none'; script-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
  artwork.head.prepend(policy)
  const freeze = artwork.createElement('style')
  freeze.textContent = '*,*::before,*::after{animation:none!important;transition:none!important;scroll-behavior:auto!important;caret-color:transparent!important}'
  artwork.head.append(freeze)
  // Override inline animation declarations as well as stylesheets.
  for (const element of artwork.querySelectorAll<HTMLElement | SVGElement>('*')) {
    if (!element.style) continue
    element.style.setProperty('animation', 'none', 'important')
    element.style.setProperty('transition', 'none', 'important')
  }
  return `<!DOCTYPE html>${artwork.documentElement.outerHTML}`
}
