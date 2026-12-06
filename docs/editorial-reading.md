# 看山插画阅读页：接入与验收

抽到卡后显示封面和概括标题；卡号与色块左右对齐，底部中央以三个递增圆点、两端细尖的向下箭头及文字提示展开。提示约 3 秒一轮缓慢下移，打开阅读时停止，返回后恢复，并跟随系统减弱动态设置静止。抽卡计数与更新时间分为两行，字号 11px、透明度 60%。进入详情后以中文刊物的标题层级阅读。牌堆的两张背卡以较明显的旋转和错位露出卡角，小屏会收拢以避免溢出。移动端三幅漫画横向滑动，页码紧贴图片下方；扁平、圆角、无描边的磨砂三角箭头在图片中部，仅滑动时显示，静止时淡出。漫画聚焦时不显示外部蓝框。首屏色块移入右上方的信息行，移除整理署名行；桌面封面由约 382px 加宽至 560px，并向上收紧空白，保留原图完整比例。桌面端自适应三列并将插图限制在 260px。语言、收藏星星、分享／保存使用 SVG，固定在右上角，阅读页没有底部操作栏。

今日页使用深蓝宋体大标题、蓝灰渐变玻璃按钮和叠卡导航图标。首次打开一张卡的正文时，阅读页的气泡指向“我的轨迹”，约 5 秒后自动收起，操作时暂停计时。“我知道了”关闭本次，勾选“下次不再出现”会在当前浏览器保存偏好。卡面的分级只显示小色块，点按展开六种颜色含义，支持 Escape 关闭。

右上角可切换中文／英文界面，选择保存在 `localStorage`；导航、按钮、系统提示与弹窗跟随语言。15 张卡片标题、正文、题目选项及用户评论保留中文，海报正文也保留中文。语言切换不重置抽卡、投票或阅读状态。

## 桌面排版与再抽卡动效

桌面主卡和抽卡按钮在内容区域居中，卡面最大 420×588px，随窗口高度缩放，按钮宽度保持 325px、高度 64px、文字 18px。卡片区在上下留白平衡的基础上单独上移 12–32px，让牌堆和按钮之间留出明显空隙；按钮中心位置保留。右上角移除昵称文字，只保留语言和头像入口，与标题同一行、向界面内侧留白。删除右侧抽卡提示框，底部复用手机端的两行小字。左侧导航高度 72px、图标 32px，导航文字统一靠右，“今日”不添加字间空格。

发卡机从底部竖直发射卡背，卡片在顶部减速，平稳回落到中央。翻面时彩带从页面上方落下。普通抽卡约 2.1 秒可操作，连抽约 1.9 秒。再抽时上一张收回发卡机。抽卡失败可以重试，重试沿用同一幂等键。系统开启减弱动态时直接揭晓。

`web/scripts/dealer-preview.mjs` 用真实 SQLite 和浏览器检查双端动效、阅读后计入轨迹、气泡偏好、额度、窄屏和失败重试，并生成双端录屏。通过 `PREVIEW_URL` 指定本地服务，录屏依赖 Playwright 的 FFmpeg。

## 本地查看

沿用现有工具链：Node ≥18、Go ≥1.22。先构建前端，再以全新内存 SQLite 启动插画内容集。

```sh
cd web
npm ci
npm run build
cd ../server
go run ./cmd/api -storage sqlite -content-set illustrated -web ../web/dist -addr 127.0.0.1:8788 -fixed-now 2026-12-05T21:00:00+08:00
```

纯 HTTP 本机预览需设置 `COOKIE_SECURE=false`，Windows PowerShell 用 `$env:COOKIE_SECURE='false'`。打开 `http://127.0.0.1:8788`，选访客体验后抽卡。访客可以投票和评论；收藏沿用原项目的权限，需绑定知乎账号。OAuth 的配置方式仍见原项目文档。

`CONTENT_SET=illustrated` 等价于 `-content-set illustrated`。默认内容集为 `legacy`。插画候选池前 15 张为 `NO.101–115`，顺序与内容稿一致，后 5 张为原演示卡 `NO.042–046`。每个账号每天最多抽 10 张，上海时间 00:00 恢复额度。

**已有日期的候选池不会被替换。** 开发验收使用新的内存测试库。后续日期未排新池时继续使用最近一组已发布的预设卡，未读卡可在以后再次抽到。自动生成卡片和内容待定。

## 内容和素材

- `server/internal/seed/illustrated.json`：15 张卡的正文、非剧透导语、首题、三段图文、延伸题、署名来源及图解边界。修改这里后需重新构建 Go 服务；已存在的种子卡不会被自动覆盖。
- `web/public/illustrations/01…15`：每组一张 9:16 封面和三张 1:1 漫画，WebP 共约 4.7 MB。只选用了用户确认的版本；水熊虫使用完整盘子版、木蛙使用俯拍封面、金鱼使用单鱼修订版。
- `docs/illustration-manifest.json`：选图原文件名与项目资源的对应表。PNG 原稿仍保留在产品设计素材库，不随网页重复打包。
- `web/public/illustrations/card-back.webp`：统一的浅蓝纸质看山卡背。
- `web/public/fonts`：Noto Serif SC 500、Noto Sans SC 可变字重、Bodoni Moda 的开源子集，分别使用项目别名 KanshanSerif／KanshanSans／KanshanDisplay，约 650 KB，保留 OFL 许可。当前子集覆盖项目和 15 张卡的文案；新增字符由系统字体兜底，扩充内容时可重新生成子集。没有打包商业字体，也不依赖 Google Fonts CDN。

排版参考：[Life 杂志跨页](https://www.itsnicethat.com/features/life-magazine-relaunch-eve-lyons-photography-publication-spotlight-021226)、[BAZAAR 文章](https://www.harpersbazaar.com/shopping/a45986960/why-dont-you-buythe-tavo-pet-car-seat-travel-system/)。核对参考页时，BAZAAR 这篇的标题声明为 NewParis Text，副题为 SangBleu Sunrise；品牌历史中使用的 Didot 与文章字体应区分。项目中文标题采用开源高对比宋体，正文和操作使用黑体。

内容稿中“所有深海鱼都没有鱼鳔”“水熊虫无敌”“琥珀昆虫必然只剩空壳”“所有神经元同时满负荷”等绝对表述已调整。文物复原色、显微与解剖图解均注明演绎边界。来源保留署名和原链接；知乎回答不会自动标成同行评审文献，历史点赞数未写进正文。

## 互动与轨迹

每张插画卡有两道独立投票：文初猜题、文末迁移理解题。导语不预先给出答案，题目均可跳过；重访会恢复选择。继续使用 `low/optimal/high` 选项键，但三种正确位置在内容中分布，前端 A/B/C 只是展示序号。占比只使用真实计数，样本少于 20 时不展示。

打开正文后，卡片自动进入“我的轨迹”，以后从轨迹回看。仅抽到、未打开正文的卡不计入阅读历史。已读卡从本人后续发牌中排除。收藏加星号角标，可用“只看收藏”筛选。取消收藏后阅读记录继续保留。

右上角分享图标生成 1080×1920 PNG 海报，包含标题、完整竖版封面、知识摘要和署名来源。支持文件分享的浏览器调用原生分享；其他浏览器可直接保存图片。保存海报不会改变收藏状态。

## 评论接口

使用现有会话与同源校验，不新增独立身份系统。评论为纯文本，1–500 字；游客会话也可以参与。用户绑定账号时，评论随原有合并事务迁移，保留 ID、文字和时间。

| 接口 | 行为 |
|---|---|
| `GET /api/v1/cards/:cardNo/comments?cursor=…` | 最新优先，每页 20 条，返回 items、total、nextCursor；未抽到的池内卡不可读取 |
| `POST /api/v1/cards/:cardNo/comments` | JSON `{body: string}`；必须携带 `Idempotency-Key`；重复重试返回首次评论，不重复新增 |

新增 `card_comments` 表与按卡号的索引，SQLite／PostgreSQL 都由现有启动迁移创建。发布沿用同源检查和会话鉴权，并增加 3 条／10 秒、12 条／分钟的评论限流。正文由 React 纯文本渲染，未使用 HTML 注入。

当前评论功能包括发布、分页、刷新保留及本人标记；不包含点赞、回复楼中楼、编辑或运营审核后台。

## 回归检查

```sh
cd server
go test ./... -count=1
go vet ./...
gofmt -l .
cd ../web
npm test
npm run build
```

真实浏览器旅程在 `web/scripts/editorial-journey.mjs`：

```sh
node scripts/editorial-journey.mjs http://127.0.0.1:8788 /path/to/screenshots
```

可通过 `CHROME_PATH` 指定本机 Chrome，否则使用 Playwright 的 Chromium。脚本覆盖 1440×1024 和 390×844：统一卡背、语言与引导偏好保留、色块说明不会误触阅读、六张卡无横向溢出、两处互动、移动横滑、桌面三列、顶部 SVG 操作、无底栏、海报实际下载、评论刷新保留、Escape 关闭、跳过猜题后一次收起、轨迹与收藏筛选。

`node scripts/editorial-responsive.mjs /path/to/screenshots` 另外检查 320px／375px 小屏：牌堆不撑宽、英文引导完整可见、中文正文保留、右上角三个矢量操作完整可点击。`card-preview.mjs` 导出同一张卡的桌面／手机翻卡前后和轨迹提示截图。

后端测试覆盖评论幂等与分页、未解锁权限、账户合并、专题池幂等、静态图片非 HTML 回退、投票与收藏权限。PostgreSQL 的真实集成用例需另外设置 `PG_TEST_DSN`；本机未配置 PostgreSQL 时，这些用例会按原项目约定跳过。

`expand-motion-preview.mjs` 验证刷新后持续循环、打开阅读时停止、返回后恢复，以及系统减弱动态时静止；带 `recordVideo` 需先执行 `npx playwright install ffmpeg`。展开提示使用原生 Web Animations API；抽卡与阅读页过渡仍由 Motion 驱动。
