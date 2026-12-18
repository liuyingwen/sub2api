import { describe, expect, it } from 'vitest'
import type { ApiKey, Group } from '@/types'
import {
  buildCreatorConfig,
  isImageCapableKey,
  isImageModelId,
  orderImageModels,
  pickImageGroup,
  pickInitialKey,
  splitKeyModels
} from '../creatorBridge'

function makeKey(id: number, overrides: Partial<ApiKey> = {}, allowImage = true): ApiKey {
  return {
    id,
    key: `sk-test-${id}`,
    name: `key-${id}`,
    status: 'active',
    group: { name: 'img', allow_image_generation: allowImage },
    ...overrides
  } as unknown as ApiKey
}

describe('creatorBridge', () => {
  it('only keeps active keys whose group allows image generation', () => {
    expect(isImageCapableKey(makeKey(1))).toBe(true)
    expect(isImageCapableKey(makeKey(2, {}, false))).toBe(false)
    expect(isImageCapableKey(makeKey(3, { status: 'inactive' }))).toBe(false)
    expect(isImageCapableKey(makeKey(4, { group: undefined }))).toBe(false)
  })

  it('prefers the stored key and falls back to the first one', () => {
    const keys = [makeKey(1), makeKey(2)]
    expect(pickInitialKey(keys, 2)?.id).toBe(2)
    expect(pickInitialKey(keys, 99)?.id).toBe(1)
    expect(pickInitialKey([], 1)).toBeNull()
  })

  it('points the playground at the same-origin gateway', () => {
    const config = buildCreatorConfig(makeKey(7), 'https://api.example.com/')
    expect(config).toEqual({
      apiUrl: 'https://api.example.com/v1',
      apiKey: 'sk-test-7',
      profileName: 'sub2api · key-7',
      provider: 'new-api',
      apiMode: 'images',
      model: 'gpt-image-2'
    })
  })

  it('picks an active image group for the auto-created key, OpenAI first', () => {
    const group = (id: number, platform: string, allow = true, status = 'active') =>
      ({ id, name: `g${id}`, platform, status, allow_image_generation: allow }) as unknown as Group
    expect(pickImageGroup([group(1, 'gemini'), group(2, 'openai')])?.id).toBe(2)
    expect(pickImageGroup([group(1, 'gemini'), group(2, 'openai', false)])?.id).toBe(1)
    expect(pickImageGroup([group(1, 'openai', true, 'inactive'), group(2, 'anthropic', false)])).toBeNull()
    expect(pickImageGroup([])).toBeNull()
  })

  it('passes the group image models to the playground, default model first', () => {
    const config = buildCreatorConfig(makeKey(7), 'https://api.example.com', ['gpt-image-2.6-sunburst', 'gpt-image-2'])
    expect(config.model).toBe('gpt-image-2.6-sunburst, gpt-image-2')
    expect(orderImageModels(['gpt-image-2.6-sunburst', 'gpt-5.5', 'gpt-image-2', 'gpt-image-2'])).toEqual([
      'gpt-image-2',
      'gpt-image-2.6-sunburst'
    ])
  })

  it('recognises the image models the gateway accepts', () => {
    for (const id of ['gpt-image-2', 'grok-imagine', 'grok-imagine-image-2.0', 'gemini-3-pro-image-preview', 'gemini-2.5-flash-image']) {
      expect(isImageModelId(id)).toBe(true)
    }
    for (const id of ['gpt-5.5', 'openai/gpt-image-2', 'claude-opus-5-5', 'gemini-3-pro']) {
      expect(isImageModelId(id)).toBe(false)
    }
  })

  it('splits group models into image models and Agent text models', () => {
    expect(
      splitKeyModels(['gpt-5.5', 'gpt-image-2', 'text-embedding-3-large', 'claude-opus-5-5', 'sora-2', 'gpt-4o-mini-tts', 'gpt-5.5'])
    ).toEqual({ image: ['gpt-image-2'], text: ['gpt-5.5', 'claude-opus-5-5'] })
  })

  it('adds the Agent text config only when there are text models', () => {
    const imageKey = makeKey(1)
    const agentKey = { ...makeKey(2), name: 'chat', key: 'sk-chat' }
    expect(buildCreatorConfig(imageKey, 'https://a.example', ['gpt-image-2'], { key: agentKey, models: ['gpt-5.5'] }).agent).toEqual({
      apiKey: 'sk-chat',
      profileName: 'sub2api Agent · chat',
      models: ['gpt-5.5']
    })
    expect(buildCreatorConfig(imageKey, 'https://a.example', [], { key: agentKey, models: [] }).agent).toBeUndefined()
    expect(buildCreatorConfig(imageKey, 'https://a.example').agent).toBeUndefined()
  })
})
