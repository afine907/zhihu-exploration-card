# 104 服务器内存与 OOM 治理计划

> 采集时间：2026-12-06　机器：2 vCPU / 1.83 GiB / swap 2 GiB / 根分区 40 G（已用 80 %）
> 背景：同机跑了 7 个容器，本项目只占其中约 60 MB，其余是 kit / 搜索 / 对象存储等旁路服务。

## 一、当前内存画像（实测）

### 容器（cgroup 口径）

| 容器 | 当前 | 历史峰值 | 限额 | 归属 |
|---|---:|---:|---|---|
| searxng | 137 MB | 190 MB | **无** | 独立 `docker run`，restart=always |
| akit-minio | 144 MB | 186 MB | **无** | agent-kit-admin compose |
| akit-server | 92 MB | 133 MB | **无** | 独立 `docker run`，restart=no |
| zhihu-exploration-card-db-1 | 34 MB | 50 MB | 384 MB | 本项目 |
| akit-db | 30 MB | 56 MB | **无** | agent-kit-admin compose |
| zhihu-exploration-card-api-1 | 21 MB | 27 MB | 192 MB | 本项目 |
| zhihu-exploration-card-web-1 | 5 MB | 11 MB | 64 MB | 本项目 |
| **合计** | **~463 MB** | **~653 MB** | — | |

### 宿主机常驻（非容器）

| 进程 | RSS | 备注 |
|---|---:|---|
| dockerd | 78 MB | 其中 45 MB 已被换出 |
| containerd + 各 shim | ~86 MB | |
| systemd-journald | 34 MB | 磁盘上另有 **2.8 GB** 日志 |
| AliYunDun + AliYunDunMonitor | ~32 MB | 云盾，别动 |
| postgres 各后端（宿主可见） | ~17 MB×4 | 已计入容器 |
| user@1000 会话（tracker 等） | ~21 MB | 桌面残留 |
| openclaw-claude-code-proxy | 2 MB | |
| systemd / sshd / polkit / NetworkManager 等 | ~40 MB | |

**结论：常驻约 760 MB，`MemAvailable` 约 1.05 GB，swap 已用 215 MB。当下不紧张，但没有任何兜底。**

## 二、风险排序（按真实杀伤力）

1. **磁盘 80 %（剩 7.5 G）比 OOM 更致命**：`journal 2.8 G + docker 5.0 G`。磁盘写满时 PostgreSQL 会直接拒绝写入、容器起不来，恢复比 OOM 麻烦得多。
2. **4 个容器完全无内存上限**（searxng / minio / akit-server / akit-db），合计峰值 565 MB。它们一旦失控，触发的是**全局 OOM**，内核按 oom_score 挑人——而本项目容器 `oom_score_adj=0`，和它们同分，**很可能连坐杀掉 postgres**。
3. **`vm.swappiness = 0`**：匿名页几乎不换出，内存一紧就直接 OOM，而不是先拿 swap 顶一下。这台机器已经用了 215 MB swap，说明换页是必要行为。
4. 历史 OOM 记录：7/21~7/29 每天 02:57 左右，`chrome-devtools`（uid 1000，virtual 11.6 GB）被全局 OOM 杀掉。该进程现已不存在，7/30 之后无 OOM；但若那个定时任务复苏，会再次把整机拖进 OOM。

## 三、可执行计划

### P0｜已完成 ✅

BBR 已启用并持久化到 `/etc/sysctl.d/99-bbr.conf`：
`congestion_control=bbr`、`default_qdisc=fq`、`tcp_mtu_probing=1`、`tcp_notsent_lowat=16384`。

---

### P1｜立刻做：回收磁盘（约 5 分钟，零风险，释放 2~4 G）

```bash
# 1) 期刊日志限到 200 MB（当前 2.8 G）
mkdir -p /etc/systemd/journald.conf.d
cat >/etc/systemd/journald.conf.d/size.conf <<'EOF'
[Journal]
SystemMaxUse=200M
SystemMaxFileSize=50M
EOF
systemctl restart systemd-journald
journalctl --vacuum-size=200M

# 2) 清理悬空镜像与构建缓存（不会删运行中的容器）
docker image prune -f
docker builder prune -f

# 3) 验证
df -h / ; du -sh /var/log/journal /var/lib/docker
```

目标：根分区从 80 % 降到 **70 % 以下**。

---

### P2｜立刻做：修正换页策略（1 分钟）

```bash
cat >/etc/sysctl.d/99-memory.conf <<'EOF'
# 内存吃紧时优先换出匿名页，而不是直接 OOM
vm.swappiness=10
vm.vfs_cache_pressure=50
# 给内核保留回收余量，避免瞬时分配失败
vm.min_free_kbytes=65536
EOF
sysctl --system
sysctl vm.swappiness vm.min_free_kbytes
```

---

### P3｜今天做：给 4 个无上限容器加硬约束（10 分钟，可在线生效）

```bash
# 旁路服务：限额 + 提高"可被牺牲"权重（oom_score_adj 越大越先被杀）
docker update --memory 256m --memory-swap 320m --oom-score-adj 500 searxng
docker update --memory 256m --memory-swap 320m --oom-score-adj 500 akit-minio
docker update --memory 192m --memory-swap 256m --oom-score-adj 500 akit-server
docker update --memory 256m --memory-swap 320m --oom-score-adj 500 akit-db
```

依据：这四个的峰值分别是 190 / 186 / 133 / 56 MB，限额留了 30 %~80 % 余量。

**注意**：`docker update` 对 compose 管理的容器只是临时生效，下次 `up -d` 会被编排文件覆盖。请同步写入：

- `/home/admin/.openclaw/workspace/agent-kit-admin/deploy/docker/docker-compose.yml`
  → 给 `minio`、`db` 各加 `mem_limit: 256m`、`oom_score_adj: 500`；
- `searxng`、`akit-server` 是 `docker run` 起的，建议补一份最小 compose 或写进启动脚本，否则重启即失效。

---

### P4｜今天做：让本项目容器在全局 OOM 时最后死（5 分钟）

```bash
docker update --oom-score-adj -500 zhihu-exploration-card-db-1
docker update --oom-score-adj -500 zhihu-exploration-card-api-1
docker update --oom-score-adj -300 zhihu-exploration-card-web-1
```

并写进 `deploy/compose.yaml` 的对应服务，保证重建后不丢：

```yaml
  db:
    oom_score_adj: -500
  api:
    oom_score_adj: -500
  web:
    oom_score_adj: -300
```

这样即使真发生全局 OOM，内核也优先杀 searxng/minio，而不是把演示用的 postgres 干掉。

> 另：本项目自己的限额（db 384m / api 192m / web 64m）保持不变——峰值只有 50/27/11 MB，余量充足，调小反而增加自伤风险。

---

### P5｜演示当天（手动，释放 ~400 MB）

```bash
docker stop searxng akit-minio akit-server akit-db
free -h            # 预期 MemAvailable 回到 1.4 GB 以上
# 演示结束后按需恢复
docker start akit-minio akit-db akit-server searxng
```

如果这些旁路服务演示期间仍需要（比如 Claude 代理要用 minio），只停 `searxng`（137 MB）也能明显缓解。

---

### P6｜长期：加一层自动兜底（可选，20 分钟）

写一个每 5 分钟跑一次的守护脚本，`MemAvailable` 低于阈值时先重启最"肥"的旁路容器，而不是等内核 OOM：

```bash
cat >/usr/local/bin/mem-guard.sh <<'EOF'
#!/bin/bash
avail=$(awk '/^MemAvailable/{print int($2/1024)}' /proc/meminfo)
if [ "$avail" -lt 150 ]; then
  logger -t mem-guard "MemAvailable=${avail}MB, restart searxng"
  docker restart searxng >/dev/null 2>&1
fi
EOF
chmod +x /usr/local/bin/mem-guard.sh
echo '*/5 * * * * root /usr/local/bin/mem-guard.sh' >/etc/cron.d/mem-guard
```

---

### P7｜可选：zram（内存压缩交换，适合 1.8 G 小机器）

```bash
modprobe zram
echo lz4 >/sys/block/zram0/comp_algorithm
echo 512M >/sys/block/zram0/disksize
mkswap /dev/zram0 && swapon -p 100 /dev/zram0
```

等效于凭空多出 0.5~1 GB 可用内存（压缩比约 2~3:1），代价是少量 CPU（这台 2 核基本空闲）。
需要写进 `/etc/rc.local` 或 systemd unit 才能持久化；**建议先做 P1~P4，观察一周再决定**。

---

## 四、验收

```bash
free -h                                   # MemAvailable ≥ 1.0 GB，swap 使用 < 400 MB
df -h /                                   # 使用率 < 75%
docker stats --no-stream                  # 所有容器 MEM % 远低于限额
for c in $(docker ps -q); do cat /sys/fs/cgroup/memory/docker/$c/memory.failcnt; done   # 全为 0
dmesg -T | grep -c oom-kill               # 无新增
```

## 五、一句话

> 项目本身只吃 60 MB，**OOM 风险全部来自同机的 searxng / minio / akit 系**。先清 2.8 G 日志、把 swappiness 调到 10、给那四个容器加 256 MB 硬上限并把它们的 `oom_score_adj` 提到 500，再把本项目调成 -500——半小时内就能把"postgres 被连坐"的概率降到接近零。
