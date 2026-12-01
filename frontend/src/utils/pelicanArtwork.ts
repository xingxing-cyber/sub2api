// Always pair this document with sandbox="allow-scripts" (without
// allow-same-origin). Inline animation runs in the frame, never in the app.
export function pelicanHTMLDocument(html: string): string {
  const policy = "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; frame-src 'none'; object-src 'none'; base-uri 'none'; form-action 'none'"
  const meta = `<meta http-equiv="Content-Security-Policy" content="${policy}">`
  // Place the policy before any content, including documents from older APIs.
  return `<!DOCTYPE html>${meta}${html}`
}
