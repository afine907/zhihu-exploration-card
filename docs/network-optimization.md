# 104 服务器网络访问优化报告

> 测量时间：2026-12-06　测量对象：`47.253.141.104`（阿里云 us-east-1b）
> 结论面向：给评委演示时的访问速度与可达性

## 一、结论先行

1. **只上 CDN 解决不了问题**。当前真正的瓶颈是「无域名 / 无 HTTPS / 非标端口 8088」+「跨太平洋 200ms+ RTT 且 1.3% 重传」，以及一件马上要发生的事——仓库里的 `illustrations`（7.1 MB）+ `fonts`（1.3 MB）**还没有部署**，一旦发布，首页体积从 428 KB 涨到约 7 MB。
2. **推荐路线**（按性价比排序）：
   `BBR 调优` → `域名 + TLS + 443 + HTTP/2` → `香港轻量反代 + 云解析分线路` → `图片/字体瘦身` → `（可选，需备案）大陆 CDN`。
3. **大陆 CDN 短期内不可行**：阿里云 CDN / DCDN / 腾讯 EdgeOne 的**中国大陆节点都要求域名完成 ICP 备案**，而备案需要大陆服务器接入 + 2~3 周审核。目前没有大陆节点，这条路赶不上演示。
4. **Cloudflare 免费版不要当成大陆方案**：免费套餐不含大陆节点，大陆访客默认被路由到美国边缘，社区普遍称之为"减速器"。它对**海外/走 VPN 的评委**有一定帮助，但对大陆直连是负收益。

---

## 二、现状体检（实测数据）

| 项目 | 实测值 | 判断 |
|---|---|---|
| 地域 | us-east-1b（弗吉尼亚） | 到中国大陆 RTT 约 220~280 ms |
| 公网入口 | `http://47.253.141.104:8088` | 无域名、无 TLS、非 80/443 |
| Web 服务器 | nginx/1.27.5 | 仅 HTTP/1.1 |
| 压缩 | gzip on | 无 brotli |
| 主 JS | 322.8 KB（gzip 后 126.2 KB） | 单 chunk，未按路由拆分 |
| CSS | 26.6 KB | — |
| 线上 dist 总大小 | 428 KB | 老镜像（12-04），不含插图/字体 |
| 待发布静态资源 | illustrations 7.1 MB（93 个 webp，最大 302 KB）+ fonts 1.3 MB | **尚未上线**，上线后首页约 7 MB |
| TCP 累计重传率 | 394,950 / 29,385,847 ≈ **1.34 %** | 跨洋链路典型丢包，cubic 会被砍半带宽 |
| 拥塞控制 | `cubic` | **BBR 可用但未启用**（`tcp_bbr` 模块可正常加载） |
| 出口带宽 | 实测 ≥ 43 MB/s | 带宽本身不是瓶颈 |
| 资源 | 2 vCPU / 1.8 GiB，与 akit-server、akit-db、minio、searxng 等 5 个容器共享；根分区 80 % | 演示期有 OOM / 磁盘风险 |

---

## 三、瓶颈归因（按人群拆开看）

### A. 会科学上网的评委（本次主要人群）

他们的出口通常在**香港 / 日本 / 新加坡**，链路是「中国 → VPN 落地 → 美国东岸」，
RTT 仍在 180~250 ms。此时瓶颈是：

- **没有 HTTPS → 用不了 HTTP/2**：HTTP/1.1 每域名 6 连接、无多路复用，20 多个请求在 200 ms RTT 上排长队；
- **TLS/连接建立被放大**：每个新连接 1~2 个 RTT；无 TLS 反而少一次握手，但换来的是队头阻塞和连接排队；
- **首包体积**：7 MB 静态资源 ÷ 有效带宽（丢包后实际可能只有 1~3 Mbps）≈ 20 秒以上；
- **非标端口 8088**：部分公司网络/酒店网络只放行 80/443，直接被拦。

→ 对这群人，**收益最大的是「HTTPS+HTTP/2 + BBR + 体积瘦身」，CDN 只排第四**。

### B. 不走 VPN 的大陆访客

跨太平洋直连 + 高丢包，任何"优化源站"的手段都只是从"很慢"到"慢"。
唯一有效的是**在港/新放一个入口**（免备案），或**备案后上大陆 CDN**。

---

## 四、方案对比

| 方案 | 大陆需备案 | 预估成本 | 主要收益 | 工期 | 风险 |
|---|---|---|---|---|---|
| ① BBR + 内核调优 | 否 | 0 | 丢包链路吞吐 +30%~200% | 10 分钟 | 低 |
| ② 域名 + Let's Encrypt + 443 + HTTP/2 | 否（域名本身无需） | 域名约 60~90 元/年，证书免费 | 去掉非标端口风险、启用 h2、可上 CDN | 2 小时 | 中（需改 OAuth 回调/Origin/Cookie） |
| ③ 香港轻量做反代（静态缓存 + API 直通） | 否 | 约 300~600 元/年（2C2G，25~39 元/月起） | 大陆 RTT 220 → ~50 ms，静态全部命中 | 1 天 | 中（要透传真实 IP） |
| ④ 香港全量双活部署 | 否 | 约 600 元/年 | 动态接口也本地化，最快 | 2 天 | 高（抽卡状态/会话分裂） |
| ⑤ 阿里云 CDN / DCDN 大陆节点 | **是（ICP）** | 流量计费，约 0.2~0.3 元/GB | 静态最优、含动态加速 | 备案 2~3 周 | 高（赶不上演示） |
| ⑥ 腾讯 EdgeOne | 大陆要备案；纯海外版免 | 有免费额度 | 与 ⑤ 类似 | 1 天 | 中 |
| ⑦ Cloudflare 免费版 | 否 | 0 | 海外评委略有收益；大陆**变慢** | 1 小时 | 低（但别当大陆方案） |
| ⑧ 图片/字体瘦身 | 否 | 0 | 首屏 -5 MB 以上 | 半天 | 低 |

**推荐组合：① + ② + ⑧ 必做，③ 强烈建议，⑤/⑥ 视备案条件决定。**

---

## 五、执行清单（可直接照做）

### P0｜10 分钟，零成本：开 BBR

服务器内核已带 `tcp_bbr`，只是没启用。1.34% 的重传率下，cubic 会反复减窗，BBR 收益明显。

```bash
cat >/etc/sysctl.d/99-bbr.conf <<'EOF'
net.core.default_qdisc=fq
net.ipv4.tcp_congestion_control=bbr
net.ipv4.tcp_notsent_lowat=16384
net.ipv4.tcp_slow_start_after_idle=0
net.ipv4.tcp_mtu_probing=1
EOF
sysctl --system
sysctl net.ipv4.tcp_congestion_control   # 应输出 bbr
```

`tcp_mtu_probing=1` 很关键：跨境链路上的 PMTU 黑洞会让大包被静默丢弃，表现为"能打开但下载卡住"。

### P1｜2 小时：域名 + HTTPS + HTTP/2

这一项同时解决四件事：非标端口被拦、无 HTTP/2、`COOKIE_SECURE` 必须为 false、知乎 OAuth 回调只能是域名。

1. 阿里云买域名（`.com` 约 60~90 元/年），**云解析**免费加 A 记录指向 `47.253.141.104`；
2. 用 acme.sh / certbot 签 Let's Encrypt 证书，挂到 nginx；
3. nginx 新增 443 server（`listen 443 ssl http2;`），80 跳转 443；安全组放行 443；
4. **同步改三处，否则写接口会 403 / 登录失效**：
   - `ALLOWED_ORIGINS=https://your.domain`（`APP_ENV=production` 下不配就一律拒绝写请求）；
   - `COOKIE_SECURE=true`；
   - `ZHIHU_OAUTH_REDIRECT_URI=https://your.domain/api/v1/auth/zhihu/callback`，并在开放平台登记一致。

建议在 nginx 里顺手加：

```nginx
keepalive_timeout 65;
keepalive_requests 1000;
http2_max_concurrent_streams 128;
ssl_session_cache shared:SSL:10m;
ssl_session_timeout 1d;
gzip_static on;   # 若构建期产出 .gz；br 需 ngx_brotli 或换 Caddy
```

### P2｜1 天：香港轻量做边缘反代（免备案，性价比最高）

```
浏览器 ──(智能解析)──┬─ 大陆线路 ─▶ 香港轻量 nginx ──(静态命中本地 / API proxy_pass)──▶ 47.253.141.104:8088
                     └─ 海外线路 ─▶ 47.253.141.104:8088
```

- 阿里云香港轻量应用服务器 2C2G 约 25~39 元/月（约 300 元/年起），免备案，200 Mbps 峰值；
- 香港 nginx 只做两件事：`/assets/ /illustrations/ /fonts/` 本地缓存（`proxy_cache`，容量 500 MB 足够），`/api/`、`/readyz` 直接反代；
- **必须有 `proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;`**，后端限流按 IP 分桶，否则所有用户被算成同一个 IP；
- 云解析加「境内 / 境外」分线路：境内 → 香港 IP，境外 → 美国 IP；
- 好处：不用改后端、不用同步数据库、抽卡状态仍只有一份。

如果要做「④ 全量双活」，注意会引入会话与抽卡状态分裂，演示场景不建议。

### P3｜半天：把 7 MB 压到 1.5 MB 以内（比 CDN 更直接）

- 93 张 webp 里有 300 KB 的封面，转 AVIF 或 webp q≈55~60，通常可降 50%~70%；
- 已有 `cover-480/960` 的 srcset，确认**首屏只 preload 当前卡的封面**，其余 `loading="lazy"`；
- 字体：`KanshanSans.woff2` 368 KB 是全集兜底，真正首屏应只命中 `subset`（309 KB / 208 KB）——子集还能再按首屏用字裁剪；`font-display: swap` 已开；
- **删掉 `index.html` 里 Google Fonts 的外链**：大陆被墙，虽然用了 `media="print"` 非阻塞，但 `onload` 后仍会发起请求并长时间挂起，白占连接。

### P4｜可选：备案后上 CDN

如果后续有长期运营需求：用一台大陆 ECS 做接入主体完成 ICP 备案（2~3 周），之后可上阿里云 CDN/DCDN 或腾讯 EdgeOne 的大陆节点。**对一次演示来说不划算。**

---

## 六、演示前 Checklist

- [ ] BBR 已生效（`sysctl net.ipv4.tcp_congestion_control` = bbr）
- [ ] `https://域名` 可访问，443 放行，`/readyz` 200
- [ ] `ALLOWED_ORIGINS` / `COOKIE_SECURE` / OAuth 回调已随域名更新，写接口实测不 403
- [ ] 预热：用脚本把所有 `illustrations`、`fonts` 拉一遍，让香港缓存/边缘先热
- [ ] 若不用同机其它服务，演示期 `docker stop akit-server akit-db akit-minio searxng` 释放内存（当前 1.8 G 已用 835 M）
- [ ] 准备 A/B 两个入口（直连 IP 与域名），一个挂了切另一个
- [ ] 根分区已用 80%，清一次 `docker system prune` 与旧镜像

---

## 七、验收指标

| 指标 | 优化前（估） | 目标 |
|---|---|---|
| 大陆直连首屏 TTFB | 400~900 ms | < 200 ms（走香港） |
| 大陆首屏 LCP | 8~20 s | < 3 s |
| 首页传输总量 | 428 KB（现）/ ~7 MB（发布后） | < 1.5 MB |
| 走 VPN 评委首屏 | 4~8 s | < 2 s |

测量方式：`itdog.cn` / `boce.com` 多节点 ping 与 HTTP 测速；WebPageTest 选「Hong Kong」与「Shanghai」节点各跑一次；`curl -w '%{time_starttransfer}'` 比对直连与香港入口。

---

## 八、坑位提醒

1. **备案是硬门槛**，不是钱的问题；没有大陆服务器就没有备案主体，CDN 大陆节点开不了。
2. **域名一变，三处配置必须同步**（Origin 白名单、Cookie Secure、知乎回调），漏一处就是写接口 403 或登录死循环。
3. **CDN 绝不能缓存 `index.html`**（现有配置已 `no-store`），否则发版后用户拿到旧 bundle。
4. **香港反代必须透传真实 IP**，否则限流与审计全部失真。
5. **`/illustrations/` 与 `/fonts/` 是稳定路径不带 hash**，缓存要短于 `assets`（当前 30 天 + `stale-while-revalidate` 是合理的）。
6. 当前线上镜像是 12-04 的旧构建，**perf 分支还没发布**；发布后体积会骤增，建议「先瘦身、再发布」。

---

## 九、一句话总结

> 评委能翻墙，所以**别把预算花在 CDN 上**：先开 BBR、上域名和 HTTPS 用 HTTP/2、把 7 MB 资源压到 1.5 MB，这三件事一天内能把首屏从十几秒拉到 2 秒级；想让大陆不翻墙也能进，加一台 300 元/年的香港轻量做反代即可，比备案走 CDN 快且便宜。
