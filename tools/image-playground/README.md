# 创作者平台 · 生图（GPT Image Playground 嵌入版）

用户端「创作者平台 → 生图」嵌入的是 [CookSleep/gpt_image_playground](https://github.com/CookSleep/gpt_image_playground)（MIT），
以静态文件形式放在 `frontend/public/creator/image/`，由 sub2api 同源提供（`/creator/image/`）。

## 文件

- `build.sh`：拉取固定上游 commit → 应用补丁 → 构建 → 复制产物到 `frontend/public/creator/image/`
- `sub2api.patch`：对上游的修改
  - 新增 `src/lib/sub2apiBridge.ts`：从父窗口 `window.__SUB2API_CREATOR__` 读取网关地址与 API Key，静默导入为 `sub2api-creator` 配置（Key 不经过地址栏，不会进服务端日志）
  - 去掉打赏弹窗，清空上游公告，嵌入版不注册 Service Worker

构建时的环境变量：`VITE_SUB2API_EMBED=true`、`VITE_SHOW_CONFIG_CHANGE_DIALOG=false`、
`VITE_DEFAULT_UI_FONT=system`、`VITE_DEFAULT_MONO_FONT=system`（不从公共 CDN 加载字体）。

## 更新上游

```bash
tools/image-playground/build.sh <新 commit>
```

补丁冲突时：在临时目录手动解决后 `git diff > tools/image-playground/sub2api.patch`，
并更新 `build.sh` 里的 `UPSTREAM_COMMIT`。产物需要提交到仓库（Dockerfile 不构建它）。

## 运行时

- 父页面：`frontend/src/views/user/CreatorView.vue`，选择 API Key 后写入 `window.__SUB2API_CREATOR__` 并加载 iframe
- 后端：`backend/internal/web` 对 `/creator/image/` 返回子目录 `index.html`，并放开同源 iframe 嵌入
- 生成记录保存在浏览器 IndexedDB（`gpt-image-playground`），计费与使用记录走网关正常扣费
