import type { AccountBatchTestItemStatus } from '@/api/admin/accounts'

export interface BatchTestPreset {
  id: string
  nameKey: string
  descriptionKey: string
  prompt: string
  maxTokens: number
  expectHtml: boolean
}

export type ReasoningEffortValue = 'max' | 'xhigh' | 'high' | 'medium' | 'low' | ''

export const DEFAULT_REASONING_EFFORT: ReasoningEffortValue = 'max'

export const REASONING_EFFORT_OPTIONS: readonly { value: ReasoningEffortValue; labelKey: string }[] = [
  { value: 'max', labelKey: 'admin.accountBatchTest.reasoningEffortOptions.max' },
  { value: 'xhigh', labelKey: 'admin.accountBatchTest.reasoningEffortOptions.xhigh' },
  { value: 'high', labelKey: 'admin.accountBatchTest.reasoningEffortOptions.high' },
  { value: 'medium', labelKey: 'admin.accountBatchTest.reasoningEffortOptions.medium' },
  { value: 'low', labelKey: 'admin.accountBatchTest.reasoningEffortOptions.low' },
  { value: '', labelKey: 'admin.accountBatchTest.reasoningEffortOptions.default' }
]

export const DEFAULT_PELICAN_PROMPT =
  '帮我生成html，内容是svg绘制鹈鹕骑自行车2D动画，不用进行测试，不使用任何 SKILL，不读取任何文件。'

// Registry of batch model tests; new test cases can be appended here.
export const BATCH_TEST_PRESETS: readonly BatchTestPreset[] = [
  {
    id: 'pelican_svg',
    nameKey: 'admin.accountBatchTest.presets.pelicanSvg.name',
    descriptionKey: 'admin.accountBatchTest.presets.pelicanSvg.desc',
    prompt: DEFAULT_PELICAN_PROMPT,
    maxTokens: 16384,
    expectHtml: true
  }
]

// Offline, opaque-origin sandbox CSP: allows inline animation scripts/styles
// and data: assets, while blocking all external requests, eval, and navigation.
const OFFLINE_SANDBOX_CSP =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:;"

/**
 * Extracts a renderable HTML document from raw LLM text output.
 * Supports fenced markdown blocks, raw HTML documents, and bare SVG snippets.
 */
export function extractHtmlDocument(raw: string): string | null {
  const trimmed = raw.trim()
  if (!trimmed) return null

  const fencedRegex = /```(?:html|htm|svg|xml)?\s*\r?\n([\s\S]*?)```/gi
  const fencedCandidates: string[] = []
  let match: RegExpExecArray | null
  while ((match = fencedRegex.exec(trimmed)) !== null) {
    const content = match[1]?.trim()
    if (content) fencedCandidates.push(content)
  }

  for (const candidate of fencedCandidates) {
    const doc = normalizeHtmlOrSvg(candidate)
    if (doc) return doc
  }

  return normalizeHtmlOrSvg(trimmed)
}

function normalizeHtmlOrSvg(text: string): string | null {
  const doctypeMatch = text.match(/<!doctype\s+html[\s\S]*?<\/html>/i)
  if (doctypeMatch) return doctypeMatch[0].trim()

  const htmlMatch = text.match(/<html\b[\s\S]*?<\/html>/i)
  if (htmlMatch) return `<!DOCTYPE html>\n${htmlMatch[0].trim()}`

  // Handle truncated HTML responses that still contain renderable body/svg.
  const openHtmlIdx = text.search(/<!doctype\s+html|<html\b/i)
  if (openHtmlIdx >= 0 && /<(?:svg|body|div|canvas)\b/i.test(text.slice(openHtmlIdx))) {
    return text.slice(openHtmlIdx).trim()
  }

  const svgMatch = text.match(/<svg\b[\s\S]*?<\/svg>/i)
  if (svgMatch) {
    return wrapBareSvg(svgMatch[0].trim())
  }

  return null
}

function wrapBareSvg(svg: string): string {
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<style>
  html, body { margin: 0; padding: 0; width: 100%; height: 100%; display: flex; align-items: center; justify-content: center; background: #ffffff; overflow: hidden; }
  svg { max-width: 100%; max-height: 100%; width: auto; height: auto; }
</style>
</head>
<body>
${svg}
</body>
</html>`
}

/**
 * Reads the active page's CSP nonce from the host document's script tags.
 * Browsers clear the DOM `nonce` attribute after parsing, so the IDL property
 * `HTMLScriptElement.nonce` must be checked first.
 */
export function getDocumentCspNonce(): string {
  if (typeof document === 'undefined') return ''
  const scripts = document.querySelectorAll('script')
  for (const script of scripts) {
    const nonce = (script as HTMLScriptElement).nonce || script.getAttribute('nonce') || ''
    if (nonce) return nonce
  }
  return ''
}

/**
 * Prepares an HTML document for isolated offline sandbox iframe rendering.
 * Keeps inline <script> animations intact (for requestAnimationFrame / SVG DOM
 * rigs) while stripping external <script src=...>, meta refresh, and injecting
 * a strict no-network CSP. Must be paired with <iframe sandbox="allow-scripts">
 * (without allow-same-origin) so the frame runs in an opaque null origin.
 *
 * When the host page carries a nonce-based HTTP `script-src` CSP header (which
 * `<iframe srcdoc>` inherits per CSP3), propagates the document's nonce onto
 * inline `<script>` tags so generated JS animations can execute offline.
 */
export function buildSandboxPreviewSrcdoc(html: string, cspNonce?: string): string {
  if (!html) return ''
  const stripped = html
    .replace(/<script\b[^>]*\bsrc\s*=[^>]*>[\s\S]*?<\/script>/gi, '')
    .replace(/<script\b[^>]*\bsrc\s*=[^>]*\/?>/gi, '')
    .replace(/<meta[^>]*http-equiv\s*=\s*["']?refresh["']?[^>]*>/gi, '')
    .replace(/<meta[^>]*http-equiv\s*=\s*["']?content-security-policy["']?[^>]*>/gi, '')

  const rawNonce = (cspNonce ?? getDocumentCspNonce()).trim()
  const safeNonce = rawNonce.replace(/[^A-Za-z0-9+/=_-]/g, '')
  const withNonce = safeNonce
    ? stripped.replace(/<script\b([^>]*)>/gi, (_full, attrs: string) => {
        const cleanedAttrs = attrs.replace(/\s+nonce\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '')
        return `<script${cleanedAttrs} nonce="${safeNonce}">`
      })
    : stripped

  const cspMeta = `<meta http-equiv="Content-Security-Policy" content="${OFFLINE_SANDBOX_CSP}">`

  if (/<head\b[^>]*>/i.test(withNonce)) {
    return withNonce.replace(/<head\b[^>]*>/i, (headTag) => `${headTag}\n${cspMeta}`)
  }
  if (/<html\b[^>]*>/i.test(withNonce)) {
    return withNonce.replace(/<html\b[^>]*>/i, (htmlTag) => `${htmlTag}\n<head>${cspMeta}</head>`)
  }
  return `<!DOCTYPE html><html><head><meta charset="UTF-8">${cspMeta}</head><body>${withNonce}</body></html>`
}

export function createBatchRunId(now: Date = new Date()): string {
  const pad = (n: number) => String(n).padStart(2, '0')
  const stamp = [
    now.getFullYear(),
    pad(now.getMonth() + 1),
    pad(now.getDate()),
    '_',
    pad(now.getHours()),
    pad(now.getMinutes()),
    pad(now.getSeconds())
  ].join('')
  const rand = Math.floor(Math.random() * 0xffff)
    .toString(16)
    .padStart(4, '0')
  return `run_${stamp}_${rand}`
}

export type GalleryStatusFilter = 'all' | 'with_html' | 'no_html' | 'error' | 'running'

export interface FilterableGalleryItem {
  accountName: string
  platform: string
  requestedModel: string
  actualModel: string
  status: AccountBatchTestItemStatus
  hasHtml: boolean
}

export function filterGalleryItems<T extends FilterableGalleryItem>(
  items: readonly T[],
  filter: {
    status: GalleryStatusFilter
    platform: string
    search: string
  }
): T[] {
  const q = filter.search.trim().toLowerCase()
  return items.filter((item) => {
    if (filter.platform && item.platform !== filter.platform) {
      return false
    }
    switch (filter.status) {
      case 'with_html':
        if (!item.hasHtml) return false
        break
      case 'no_html':
        if (item.status !== 'no_html') return false
        break
      case 'error':
        if (item.status !== 'error' && item.status !== 'cancelled') return false
        break
      case 'running':
        if (item.status !== 'running' && item.status !== 'pending') return false
        break
    }
    if (q) {
      const hay = `${item.accountName} ${item.platform} ${item.requestedModel} ${item.actualModel}`.toLowerCase()
      if (!hay.includes(q)) return false
    }
    return true
  })
}

export function formatDurationMs(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '-'
  if (ms < 1000) return `${Math.round(ms)}ms`
  return `${(ms / 1000).toFixed(1)}s`
}
