export default {
  accountBatchTest: {
    title: '账号批量测试',
    description: '按条件筛选账号并分别指定模型，批量运行大模型输出评测与静态效果对比',
    readOnlyHint: '纯只读探测 · 不改账号状态 · 离线隔离沙箱',
    testCase: '测试项',
    reasoningEffort: '推理强度',
    reasoningEffortOptions: {
      max: '最高 (Max)',
      xhigh: '超高 (XHigh)',
      high: '高 (High)',
      medium: '中 (Medium)',
      low: '低 (Low)',
      default: '模型默认'
    },
    concurrency: '并发数',
    prompt: '测试 Prompt',
    promptPlaceholder: '输入要发送给大模型的测试提示词',
    editPrompt: '查看 / 编辑 Prompt',
    hidePrompt: '收起 Prompt',
    resetPrompt: '恢复默认',
    tabs: {
      setup: '配置与选号',
      gallery: '效果画廊'
    },
    presets: {
      pelicanSvg: {
        name: '鹈鹕测试（SVG 2D 动画 HTML）',
        desc: '要求模型直接生成 SVG 绘制鹈鹕骑自行车 2D 动画的静态 HTML，用于横向对比模型实际生成质量'
      }
    },
    history: {
      currentRun: '当前本次测试',
      emptyShort: '暂无历史记录（保留最近 5 次）',
      newRun: '去选号重测',
      saving: '正在保存...',
      saved: '已保存本地（保留最近 5 次）',
      saveFailed: '保存历史失败',
      deleteConfirm: '确定删除这次测试历史及其本地 HTML 文件吗？',
      deleted: '历史记录已删除',
      loadingHtml: '正在加载本地 HTML...'
    },
    selection: {
      selectedCount: '已选 {count} 个账号',
      totalMatched: '共 {total} 个',
      clearSelection: '清空',
      batchModelPlaceholder: '输入或选择模型 ID 批量填充',
      batchPlatformAll: '全部已选平台',
      applyModelToSelected: '批量应用',
      loadingModels: '正在获取可用模型...',
      modelInputPlaceholder: '留空使用账号默认模型，或手填模型 ID',
      switchToCustomModel: '切换为手动输入模型',
      switchToModelSelect: '切回可用模型下拉',
      startTest: '开始批量测试 ({count})',
      stopTest: '停止测试',
      noAccountsMatched: '没有符合筛选条件的账号',
      selectAtLeastOne: '请先勾选至少一个账号',
      promptRequired: '请填写测试 Prompt'
    },
    gallery: {
      empty: '还没有测试结果，先去勾选账号并开始一次批量测试吧',
      goSetup: '去选择账号',
      noMatchedResults: '当前筛选条件下没有匹配的结果',
      filterAll: '全部',
      filterWithHtml: '有效果',
      filterNoHtml: '无 HTML',
      filterError: '失败',
      filterRunning: '运行中',
      searchPlaceholder: '搜索账号或模型...',
      allPlatforms: '全部平台',
      waiting: '排队等待中...',
      waitingResponse: '等待模型响应...',
      waitingResponseHint: '思考类模型可能需要数十秒至数分钟思考后再输出 HTML',
      thinking: '思考中（已思考 {chars} 字符）',
      streaming: '输出中（已接收 {chars} 字符）',
      cancelledHint: '测试已中止（页面刷新或手动停止）',
      retryFailed: '重测未成功 ({count})',
      noHtmlHint: '模型已正常回复，但未检测到可渲染的 HTML / SVG',
      htmlNotLoaded: '未找到本地 HTML 文件',
      enlarge: '放大对比',
      viewCode: '查看源码',
      downloadHtml: '下载 HTML',
      retry: '单卡重测',
      copyCode: '复制源码',
      copied: '已复制到剪贴板',
      prevCard: '上一个',
      nextCard: '下一个',
      sourceTitle: '源码与原始输出',
      tabHtml: '提取的 HTML',
      tabRaw: '模型原始回复',
      status: {
        pending: '等待中',
        running: '测试中',
        success: '已出图',
        no_html: '无 HTML',
        error: '失败',
        cancelled: '已中止'
      }
    }
  }
}
