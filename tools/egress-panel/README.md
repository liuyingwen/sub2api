# Egress Panel

独立的按账号出口管理面板：面板通过 sub2api Admin API 读取账号、创建代理记录并绑定账号；Xray 作为数据面，按 profile 提供本地 SOCKS5 入站，将流量固定转发到配置的中转/落地链路。

## 结构

- `panel`：Go 单二进制 + 内嵌单页 UI，监听 `127.0.0.1:18080`（仅本机）。
- `xray`：Xray-core，仅在内网 `deploy_sub2api-network` 上提供 SOCKS 入站和 gRPC API，不映射宿主机端口。
- `data/state.json`：面板状态（出口配置、本地凭据、sub2api 代理映射、健康检查）。
- `data/xray/config.json`：由面板生成/维护的 Xray 配置。
- `data/ssh_known_hosts`：面板通过 SSH 部署机器时使用的 TOFU known_hosts。

## 环境变量

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `SUB2API_ADMIN_KEY` | 可选 | sub2api Admin API Key（`x-api-key`）。不配置时只能经 sub2api 管理后台「出口管理」访问，面板用 sub2api 附带的委托令牌回调管理接口（见下文） |
| `SUB2API_URL` | `http://sub2api:8080` | sub2api 地址 |
| `SUB2API_PROXY_HOST` | `xray` | 写入 sub2api 代理记录的 host |
| `XRAY_API` | `xray:10085` | Xray gRPC API 地址 |
| `XRAY_CONFIG` | `/data/xray/config.json` | Xray 配置文件路径 |
| `STATE_FILE` | `/data/state.json` | 面板状态文件 |
| `PORT_BASE` / `PORT_LIMIT` | `21001` / `500` | 本地 SOCKS 端口范围 |
| `HEALTH_INTERVAL` | `30m` | 周期健康检查间隔，`0` 关闭 |

## 出口链路配置

面板里“机器 / 出口”就是原来的 profile。新建机器支持四种方式：

1. **节点参数**：选择 VLESS Reality / HTTPS 代理 / HTTP 代理 / SOCKS5 代理，填表单即可；后端生成 Xray outbound、分配本地端口、热加载 Xray、创建 sub2api 代理并做健康检查。
2. **订阅导入**：粘贴 Clash 订阅 URL，后端解析并返回节点清单（节点密钥不回传浏览器）；选择节点后可批量导入为独立出口。当前支持 VLESS Reality (TCP) 节点。
3. **SSH 自动部署**：填写目标机器 SSH 信息、出口端口、伪装域名 SNI。后端会：
   - 通过 SSH 预检（root 或免密 sudo、x86_64、systemd、端口占用/路径冲突）；
   - 生成 Reality 密钥、UUID、shortId，构造并校验 VLESS Reality 服务端配置；
   - 上传面板自带的 Xray 到 `/usr/local/bin/xray-egress`，写 `/etc/xray-egress/config.json` 和独立 systemd 服务 `xray-egress`；
   - 启动服务后自动创建本地出口、sub2api 代理并探测出口 IP。

   SSH 私钥只用于本次请求，不保存。要求目标机器防火墙/云安全组放行出口端口；面板无法修改云控制台安全组。目标机器已有 `xray-egress` 文件/服务或端口被占用时会拒绝部署。
4. **高级 JSON**：直接提交多跳 `hops` JSON（也是“编辑”时的编辑方式）。

SSH 自动部署目前先支持单出口直连；中转串链多跳可以继续用高级 JSON 配置，后续可扩展为面板内选择中转机器。

出口的 `hops` 是 JSON 数组，按顺序从第一跳（服务器直接拨号）到最后一跳（最终落地）：

```json
["https://user:pass@relay.example.com:28443"]
```

支持 URL 协议：`http`、`https`、`socks`、`socks5`、`socks5h`。HTTPS 代理自签证书可在 URL 后加 `?insecure=1`。

其他协议用 Xray outbound JSON 对象，例如：

```json
[
  {"protocol": "vless", "settings": {"vnext": [{"address": "relay.example.com", "port": 443, "users": [{"id": "uuid", "encryption": "none"}]}]}, "streamSettings": {"network": "tcp", "security": "reality", "realitySettings": {"serverName": "example.com", "publicKey": "..."}}},
  "socks5://user:pass@residential.example.com:1080"
]
```

多跳会通过 Xray 的 `proxySettings.tag` 逐跳链式拨号，最后一跳决定账号看到的上游出口 IP。面板自己的 `tag` 和 `proxySettings` 字段会被覆盖。

## 接口

- `GET /api/status`：sub2api / Xray 状态
- `GET /api/profiles` / `POST /api/profiles` / `GET|PUT /api/profiles/{id}`
- `DELETE /api/profiles/{id}`：删除出口（有账号绑定时拒绝；仅删本地 Xray 和 sub2api 代理记录）
- `POST /api/profiles/{id}/probe`：通过该出口探测实际 IP
- `POST /api/profiles/{id}/sync`：为未同步的出口创建 sub2api 代理记录
- `POST /api/subscription/parse`：解析 Clash 订阅，返回可用节点清单（不含凭据）
- `POST /api/subscription/import`：批量导入选中的订阅节点为出口
- `POST /api/machines/provision`：SSH 自动部署新机器并接入为出口
- `GET /api/accounts`：账号列表（含当前出口/绑定状态）
- `POST /api/assign`：`{"account_ids":[1],"profile_id":"..."}` 绑定账号出口
- `POST /api/unassign`：`{"account_ids":[1]}` 设为直连（仅限面板管理的出口）

绑定账号通过 `PUT /api/v1/admin/accounts/{id}` 写入 `proxy_id`；`proxy_id=0` 清除绑定。sub2api 版本差异由面板的适配层吸收。

## 接入 sub2api 管理后台

sub2api 配置 `EGRESS_PANEL_URL=http://egress-panel:18080` 后，管理员菜单「出口管理」以同源 iframe 嵌入本面板：

- 页面经 `/api/v1/egress-panel/` 提供，接口经 `/api/v1/egress-panel/api/*` 转发；sub2api 先做管理员鉴权并记审计日志。
- sub2api 不把管理员的 JWT 转给面板（JWT 有会话绑定，从面板容器发出会撤销管理员会话），而是为每次请求签发一个 10 分钟有效的委托令牌，放在 `X-Sub2API-Delegation` 头里。面板调用 sub2api 时原样带回；令牌只能访问面板用到的几个管理接口（版本、账号列表/详情/改代理、代理列表/新建/删除），审计日志记在当前管理员名下。
- 因此 `SUB2API_ADMIN_KEY` 可以不配。所有 sub2api 调用都在处理网页请求时同步完成，后台健康检查和出口探测不调用 sub2api。
- 绕过 sub2api 直接访问面板时没有委托令牌，涉及 sub2api 的操作会报「缺少 sub2api 凭据」。

## 安全

- 配置了 sub2api Admin Key 时只通过 `.env` 注入，面板 API 不返回该 Key；推荐不配置，改走上面的委托令牌。
- 面板只监听宿主机回环地址和 Docker 内网；日常经 sub2api 管理后台访问，也可以通过 SSH 隧道直连：
  `ssh -L 18080:127.0.0.1:18080 ubuntu@SERVER`
- 出口本地 SOCKS 端口只在 Docker 内网开放，且每个出口有独立随机用户名/密码。
- Xray 默认出站为 blackhole；未知/路由失败流量不会直连。
- 出口失败时面板不会自动切换 IP 或返回直连；需人工处理/重新分配。
- SSH 私钥不进日志、不落盘、不保存；面板镜像内包含 `openssh-client`。删除通过 SSH 部署的出口不会自动清理远端 `xray-egress` 服务（面板没有保存 SSH 凭据），需要手动登录目标机器停用/删除服务，或后续扩展带凭据的清理流程。
