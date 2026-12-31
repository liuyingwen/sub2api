import { describe, expect, it } from 'vitest'
import {
  BATCH_TEST_PRESETS,
  DEFAULT_PELICAN_PROMPT,
  DEFAULT_REASONING_EFFORT,
  REASONING_EFFORT_OPTIONS,
  buildSandboxPreviewSrcdoc,
  createBatchRunId,
  extractHtmlDocument,
  filterGalleryItems
} from '../accountBatchTestUtils'

describe('accountBatchTestUtils', () => {
  it('registers the pelican SVG test with the requested prompt and max default reasoning effort', () => {
    expect(BATCH_TEST_PRESETS[0].id).toBe('pelican_svg')
    expect(BATCH_TEST_PRESETS[0].prompt).toBe(DEFAULT_PELICAN_PROMPT)
    expect(DEFAULT_PELICAN_PROMPT).toContain('鹈鹕骑自行车2D动画')
    expect(DEFAULT_PELICAN_PROMPT).toContain('不使用任何 SKILL')
    expect(DEFAULT_REASONING_EFFORT).toBe('max')
    expect(REASONING_EFFORT_OPTIONS[0].value).toBe('max')
  })

  it('extracts HTML from fenced markdown code blocks', () => {
    const raw = `Here is the animation:\n\`\`\`html\n<!DOCTYPE html>\n<html><body><svg><circle r="5"/></svg></body></html>\n\`\`\`\nDone.`
    const html = extractHtmlDocument(raw)
    expect(html).toContain('<!DOCTYPE html>')
    expect(html).toContain('<svg><circle r="5"/></svg>')
  })

  it('wraps bare SVG output into a minimal HTML document', () => {
    const raw = 'Sure:\n<svg viewBox="0 0 100 100"><rect width="10" height="10"/></svg>'
    const html = extractHtmlDocument(raw)
    expect(html).toContain('<!DOCTYPE html>')
    expect(html).toContain('<svg viewBox="0 0 100 100">')
  })

  it('returns null when output has no HTML or SVG', () => {
    expect(extractHtmlDocument('Hello! I am ready to help.')).toBeNull()
  })

  it('preserves inline animation scripts while blocking external scripts and network via CSP', () => {
    const raw =
      '<!DOCTYPE html><html><head><title>Pelican</title><script src="https://evil.example/a.js"></script></head><body><svg></svg><script>requestAnimationFrame(() => {})</script></body></html>'
    const safe = buildSandboxPreviewSrcdoc(raw, '')
    expect(safe).not.toContain('evil.example')
    expect(safe).toContain('requestAnimationFrame')
    expect(safe).toContain('Content-Security-Policy')
    expect(safe).toContain("default-src 'none'")
    expect(safe).toContain("script-src 'unsafe-inline'")
    expect(safe).toContain("style-src 'unsafe-inline'")
    expect(safe).toContain('<svg></svg>')
  })

  it('propagates the parent document CSP nonce onto inline scripts for srcdoc inheritance', () => {
    const raw =
      '<!DOCTYPE html><html><head><script src="https://evil.example/a.js"></script></head><body><svg></svg><script nonce="fake">requestAnimationFrame(() => {})</script></body></html>'
    const safe = buildSandboxPreviewSrcdoc(raw, '3rxfx4AF+n0jzBlTAxoV6Q==')
    expect(safe).not.toContain('evil.example')
    expect(safe).not.toContain('nonce="fake"')
    expect(safe).toContain('<script nonce="3rxfx4AF+n0jzBlTAxoV6Q==">requestAnimationFrame(() => {})</script>')
    expect(safe).toContain("default-src 'none'")
  })

  it('filters gallery items by status, platform, and search keyword', () => {
    const items = [
      { accountName: 'claude-prod', platform: 'anthropic', requestedModel: 'claude-sonnet-4-6', actualModel: 'claude-sonnet-4-6', status: 'success' as const, hasHtml: true },
      { accountName: 'gpt-main', platform: 'openai', requestedModel: 'gpt-5.2', actualModel: 'gpt-5.2', status: 'no_html' as const, hasHtml: false },
      { accountName: 'gemini-err', platform: 'gemini', requestedModel: 'gemini-2.5-pro', actualModel: '', status: 'error' as const, hasHtml: false }
    ]

    expect(filterGalleryItems(items, { status: 'with_html', platform: '', search: '' })).toHaveLength(1)
    expect(filterGalleryItems(items, { status: 'error', platform: '', search: '' })[0].accountName).toBe('gemini-err')
    expect(filterGalleryItems(items, { status: 'all', platform: 'openai', search: 'gpt' })).toHaveLength(1)
  })

  it('creates run IDs matching backend validation rules', () => {
    const id = createBatchRunId(new Date('2026-12-31T09:30:00Z'))
    expect(id).toMatch(/^[a-zA-Z0-9_-]{4,64}$/)
  })
})
