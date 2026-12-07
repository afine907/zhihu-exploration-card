# 知乎 OAuth 登录与用户数据接入

实现：`server/internal/zhihu`（协议客户端）+ `server/internal/transport/http/zhihu.go`（路由/回调/数据接口）+ `web/src/pages/ZhihuProfilePage.tsx`（用户主页）。

## 1. 流程

```
浏览器                    应用后端                        知乎
  │  GET /api/v1/auth/zhihu/authorize?returnTo=/today
  │────────────────────────▶│ 302 + state cookie + returnTo cookie
  │◀────────────────────────│
  │  GET openapi.zhihu.com/authorize?redirect_uri&app_id&response_type=code&state
  │─────────────────────────────────────────────────────────▶│
  │  用户确认授权
  │◀──────────── 302 {redirect_uri}?authorization_code=… ────│
  │  GET /api/v1/auth/zhihu/callback?authorization_code=…
  │────────────────────────▶│ POST /access_token（app_id+app_key+code）
  │                         │───────────────────────────────▶│
  │                         │◀──── {access_token, expires_in}
  │                         │ GET /user（Bearer access_token）
  │                         │───────────────────────────────▶│
  │                         │ 建/复用用户 → 存令牌 → 建会话
  │◀──── 302 {returnTo 或 /today} ───│
```

要点：

- **回调参数是 `authorization_code`**（知乎实测），但 token 接口的表单字段仍是 `code`；回调侧同时接受 `code` 以兼容协议修订。
- **知乎当前不回传 `state`**：因此 state 只做「有则校验、无则放行」，不能用它单独承担 CSRF 防护；会话 Cookie 已设 `SameSite=Lax` + `HttpOnly`。
- **OAuth 令牌只存服务端**（`zhihu_accounts.access_token`），任何接口的响应都不包含它。

## 2. 配置

按项目要求，凭证直接内置在 `server/internal/zhihu/config.go`，独立部署时无需额外注入即可运行；
同时支持同名环境变量覆盖（环境变量优先），方便轮换或 CI：

| 常量 / 环境变量 | 说明 |
|---|---|
| `BuiltinAppID` / `ZHIHU_OAUTH_APP_ID` | OAuth App ID（可公开） |
| `BuiltinAppKey` / `ZHIHU_OAUTH_APP_KEY` | OAuth App Key，**只在后端换取 token 时使用**（待填写） |
| `BuiltinAccessSecret` / `ZHIHU_ACCESS_SECRET` | 开放平台 Access Secret，读取「关注的人 / 创作」必需；已内置并实测可用 |
| `ZHIHU_OAUTH_REDIRECT_URI` | 可选。留空时按请求 `X-Forwarded-Proto` + `Host` 自动推导为 `<origin>/api/v1/auth/zhihu/callback` |
| `ZHIHU_OPENAPI_BASE` / `ZHIHU_API_GATEWAY` | 可选。指向 mock 服务，测试用 |

授权回调地址必须与知乎侧登记的 `redirect_uri` 完全一致（协议、域名、端口、路径、尾斜杠）。
本地默认是 `http://127.0.0.1:8787/api/v1/auth/zhihu/callback`，阿里云线上对应
`http://47.253.141.104:8088/api/v1/auth/zhihu/callback`。若网关/Nginx 改写了 `Host`
（例如 `proxy_set_header Host $host` 会丢掉非默认端口），务必用 `ZHIHU_OAUTH_REDIRECT_URI` 显式指定。

启动日志会打印配置是否就绪（不含任何密钥）：

```
zhihu oauth ready=true, user-data ready=false, redirect=""
```

## 3. 接口

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| GET | `/api/v1/auth/zhihu/authorize` | 公开 | 302 到知乎授权页；可选 `?returnTo=<站内路径>`（只接受以 `/` 开头且不含 `\`、`:` 的相对路径，其余一律忽略）；`?format=json` 返回授权 URL |
| GET | `/api/v1/auth/zhihu/callback` | 公开 | 换 token → 取用户 → 建会话；浏览器 302 到登录前的 `returnTo`（缺省 `/today`），`?format=json` 返回 JSON。**生产上登记的 `redirect_uri` 只有站点源**，授权完实际回到 `/?authorization_code=…`，由 `router.go` 的 `NoRoute` 根回调分支接住 |
| POST | `/api/v1/auth/zhihu/callback` | 公开 | 同上，非浏览器客户端用 |
| GET | `/api/v1/me` | 需会话 | 含 `zhihuLinked` 与 `zhihuProfile` |
| GET | `/api/v1/me/profile` | 需会话 | 知乎资料；未绑定时 `linked=false`（200，不是错误） |
| GET | `/api/v1/zhihu/followees?offset=&limit=` | 需会话 | 关注列表，`limit` 上限 50 |
| GET | `/api/v1/zhihu/contents?offset=&limit=&contentType=` | 需会话 | 创作列表，`contentType` 取 `all/answer/article/zvideo/pin/question` |

分页语义对齐上游：响应 `paging.nextOffset` 是字符串，**下一请求原样作为 `offset` 回传**，不要自己 `+limit`。

错误码：

| 码 | HTTP | 场景 |
|---|---|---|
| `40102` | 401 | 授权失败/令牌过期，需重新登录 |
| `40103` | 401 | state 不匹配 |
| `40303` | 403 | 当前用户未绑定知乎（游客） |
| `50301` | 503 | 服务端未配置 App Key 或 Access Secret |
| `50201` | 502 | 知乎上游异常 |

## 4. 数据映射与存储

`zhihu_accounts` 表（SQLite / PostgreSQL 同构，随启动迁移自动创建）：

| 列 | 说明 |
|---|---|
| `user_id` | 主键，关联 `users.id` |
| `uid` | 知乎数字 ID，**以字符串存储**（超过 JS 安全整数范围） |
| `hash_id` / `fullname` / `avatar_url` / `headline` / `description` | 资料快照 |
| `access_token` | OAuth 令牌，仅服务端 |
| `token_expires_at` | 过期时间；为空表示上游未给有效期 |

登录时会用最新资料刷新 `users.nickname / avatar_url`，右上角头像因此不会停留在旧值。
游客登录后再走知乎登录，会触发一次游客轨迹合并（原有逻辑，不重复扣卡）。

## 5. 前端

- `AppShell` 顶部右上角固定头像入口：有 `avatarUrl` 显示头像，否则显示昵称首字母；点击进 `/me/profile`。
- `/me/profile`：资料卡（头像/昵称/UID/一句话介绍/详细描述）→ 关注的人 → 创作，两个列表各自「加载更多」，按 `paging.nextOffset` 翻页。
- 未绑定时展示登录 CTA；服务端缺 Access Secret 时资料照常展示，仅列表区给出提示。
- 登录入口（`/welcome`）改为整页跳转 `/api/v1/auth/zhihu/authorize`，不再由前端拼授权参数。
- **登录回位**：`returnTo` 由后端写进一次性 Cookie（`ec_zhihu_return_to`，10 分钟，**`Path=/`**），
  回调 302 回该路径，用户登录完仍在原来的页面；不带 `returnTo` 时默认落到 `/today`。
  Path 必须是 `/`：知乎登记的 `redirect_uri` 只有站点源，回调落在 `/`，任何更窄的 Path 都收不到这个 Cookie。
  前端统一走 `web/src/lib/auth.ts` 的 `zhihuLogin()`，它默认取 `location.pathname + search + hash`。
- **引导登录的四个点位**：今日页第 4 张（弹窗）、阅读页收藏被 403 拦下（提示条内联按钮）、
  「我的轨迹」的 `guestNotice` 横幅、 「我的」页能力清单。
- **游客 3 张免费额度**：`/today` 与 `/today/draw` 对游客下发 `guestDrawLimit=3`，`remaining` 同步收敛；
  第 4 张返回 `403/40304`。今日页据此弹一次登录引导（可关闭，关掉后按钮变「登录后继续抽」），
  不消耗额度、不报错。登录合并后该字段消失，额度恢复为每日 10 张。
  合并按**并集**处理、不按每日额度截断（已确认的产品决策）：极端路径（登录抽满 → 登出换设备当游客 → 再登录）
  下当天可能超过 10 张，宁可超额也不让用户刚抽到的卡消失。

## 6. 本地联调

```bash
# 只验证跳转与回调错误分支（无需真实 app_key）
ZHIHU_OAUTH_APP_KEY=test-key ZHIHU_ACCESS_SECRET=test-secret \
  go run ./cmd/api -storage sqlite -addr 127.0.0.1:8787 -web ../web/dist

curl -si localhost:8787/api/v1/auth/zhihu/authorize | head -5   # 302 + Location
curl -s 'localhost:8787/api/v1/auth/zhihu/callback?authorization_code=fake&format=json'
```

真实授权需要：有效 `app_key` + 与登记值一致的 `redirect_uri`（公网 HTTPS）。
自动化测试用 `fakeZhihu`（`internal/transport/http/zhihu_test.go`）覆盖回调与错误映射，不依赖外网。
需要打真实接口时用 `ZHIHU_LIVE=1 go test ./internal/zhihu -run TestLiveFollowees -v`（会消耗一次用户数据额度）。

## 7. 已知边界

- 协议只返回 `access_token` 与 `expires_in`，**没有 refresh token**；过期后只能让用户重新授权（当前错误码 `40102`）。
- 没有 token 撤销/解绑接口；解绑只能删本地账号行。
- 授权回调不带 `state`，CSRF 防护依赖会话 Cookie 策略与短时效 state Cookie。
- 关注/创作数据仅限用户公开范围，`ContentSummary` 是摘要而非全文。
