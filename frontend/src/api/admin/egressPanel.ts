/**
 * 出口管理面板（egress-panel）：独立部署的服务，由后端在 /api/v1/egress-panel/ 下以管理员鉴权反向代理。
 */
import { apiClient, buildApiUrl } from '../client'

export interface EgressPanelStatus {
  enabled: boolean
}

export async function getEgressPanelStatus(): Promise<EgressPanelStatus> {
  const { data } = await apiClient.get<EgressPanelStatus>('/admin/egress-panel/status')
  return data
}

/** 面板页面地址；必须以 / 结尾，面板里的相对路径 api/... 才会落到代理的 api/ 下 */
export function egressPanelPageUrl(): string {
  return buildApiUrl('/egress-panel/')
}
