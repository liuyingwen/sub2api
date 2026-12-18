import type { ApiKey, Group } from '@/types'

/** Agent 的文本模型配置：走网关的 Responses API */
export interface CreatorAgentConfig {
  apiKey: string
  profileName: string
  models: string[]
}

/** 生图工作台（GPT Image Playground 嵌入版）从父窗口读取的配置，见 tools/image-playground */
export interface CreatorBridgeConfig {
  apiUrl: string
  apiKey: string
  profileName: string
  provider: string
  apiMode: string
  model: string
  agent?: CreatorAgentConfig
}

export type CreatorWindow = Window & { __SUB2API_CREATOR__?: CreatorBridgeConfig }

export const CREATOR_KEY_STORAGE = 'sub2api_creator_key_id'
export const CREATOR_AGENT_KEY_STORAGE = 'sub2api_creator_agent_key_id'

/** 生图工作台的默认模型；用户仍可在工作台里切换为分组支持的其他模型 */
export const CREATOR_DEFAULT_IMAGE_MODEL = 'gpt-image-2'

/** 只列出所在分组允许生图的可用 Key */
export function isImageCapableKey(key: ApiKey): boolean {
  return key.status === 'active' && key.group?.allow_image_generation === true
}

export function pickInitialKey(keys: ApiKey[], storedId: number): ApiKey | null {
  return keys.find((key) => key.id === storedId) || keys[0] || null
}

/** 用户还没有可生图的 Key 时，自动建 Key 用的名字 */
export const CREATOR_AUTO_KEY_NAME = '创作者平台'

/**
 * 自动建 Key 时选用的分组：用户可用、允许生图的分组里，优先 OpenAI 平台
 * （生图工作台走 OpenAI 兼容的图片接口），其次按列表顺序。
 */
export function pickImageGroup(groups: Group[]): Group | null {
  const usable = groups.filter((group) => group.status === 'active' && group.allow_image_generation === true)
  return usable.find((group) => group.platform === 'openai') || usable[0] || null
}

/** 网关图片接口接受的模型（与后端 validateCompatibleImagesModel 一致） */
export function isImageModelId(id: string): boolean {
  const model = id.trim().toLowerCase()
  return (
    model.startsWith('gpt-image-') ||
    model === 'grok-imagine' ||
    model === 'grok-imagine-edit' ||
    model.startsWith('grok-imagine-image') ||
    (model.startsWith('gemini-') && (model.endsWith('-image') || model.includes('-image-')))
  )
}

/** 分组可用的生图模型，默认模型排在最前（工作台默认选第一个） */
export function orderImageModels(ids: string[]): string[] {
  const models = [...new Set(ids.map((id) => id.trim()).filter(isImageModelId))]
  const index = models.indexOf(CREATOR_DEFAULT_IMAGE_MODEL)
  if (index > 0) models.unshift(...models.splice(index, 1))
  return models
}

// 不适合作 Agent 对话的模型：图像、视频、语音、向量等
const NON_CHAT_MODEL = /(image|imagine|dall-e|sora|veo|video|embed|tts|whisper|audio|speech|transcri|realtime|moderation|rerank)/i

/** 可作 Agent 文本模型（对话 + 调用工具）的模型 */
export function isAgentTextModelId(id: string): boolean {
  const model = id.trim()
  return !!model && !isImageModelId(model) && !NON_CHAT_MODEL.test(model)
}

export interface KeyModels {
  image: string[]
  text: string[]
}

export function splitKeyModels(ids: string[]): KeyModels {
  const unique = [...new Set(ids.map((id) => id.trim()).filter(Boolean))]
  return { image: orderImageModels(unique), text: unique.filter(isAgentTextModelId) }
}

/** 用 Key 查询网关 /v1/models，得到这个 Key 所在分组能用的生图、文本模型；失败时返回空列表 */
export async function fetchKeyModels(apiUrl: string, apiKey: string, signal?: AbortSignal): Promise<KeyModels> {
  try {
    const response = await fetch(`${apiUrl}/models`, { headers: { Authorization: `Bearer ${apiKey}` }, signal })
    if (!response.ok) return { image: [], text: [] }
    const body = (await response.json()) as { data?: Array<{ id?: unknown }> }
    return splitKeyModels((body.data || []).map((item) => (typeof item.id === 'string' ? item.id : '')))
  } catch {
    return { image: [], text: [] }
  }
}

export function creatorApiUrl(origin: string): string {
  return `${origin.replace(/\/+$/, '')}/v1`
}

export function buildCreatorConfig(
  key: ApiKey,
  origin: string,
  models: string[] = [],
  agent?: { key: ApiKey; models: string[] } | null
): CreatorBridgeConfig {
  return {
    ...(agent && agent.models.length
      ? {
          agent: {
            apiKey: agent.key.key,
            profileName: agent.key.name ? `sub2api Agent · ${agent.key.name}` : 'sub2api Agent',
            models: agent.models
          }
        }
      : {}),
    apiUrl: creatorApiUrl(origin),
    apiKey: key.key,
    profileName: key.name ? `sub2api · ${key.name}` : 'sub2api',
    // OpenAI 兼容的 /v1/images/generations、/v1/images/edits；同步接口不依赖对象存储
    provider: 'new-api',
    apiMode: 'images',
    // 工作台的模型列表：多个模型以 ", " 分隔；查不到分组模型时用默认模型
    model: (models.length ? models : [CREATOR_DEFAULT_IMAGE_MODEL]).join(', ')
  }
}
