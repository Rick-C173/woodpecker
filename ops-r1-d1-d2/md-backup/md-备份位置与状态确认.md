# `md/` 私有文档仓备份位置与可用性确认记录（D1–D2 运维交付）

- 确认执行时间（沙箱时钟）：2026-12-26 00:04 CST（+0800）
- 依据：迭代计划 §7.1 第 3 条（本地独立 `md/` 单点风险，需备份到受控私有远端或私有备份存储，位置记于私有运维交接卡）、§10.1 Ops 第 4 项（D2 18:00 确认位置并验证可用性）。
- **总结论：真实 `md/` 的异地/私有备份“未确认完成，当前阻塞（BLOCKED）”。** 不能虚报“已备份可用”。原因：持有 `md/` 源目录的维护者本机不在本沙箱可达范围内，且本沙箱无 GitHub/私有存储写凭据，无法代建私有远端或上传归档。运维侧已完成：候选私有接收位置预留与权限收敛、备份/恢复校验/防误推工具交付，并在合成样本上 13/13 自测通过（含真实解密恢复、`git fsck`、篡改/错口令/公开远端拦截负向用例）。

## 1. 穷举核查结果（只读、非破坏性）

1. **本机与团队共享持久盘搜索**：
   - 工作区 `/workspace` 下只有 `/workspace/woodpecker-bl1umt0o`（当前工作区分支 `trae/agent-1ca4c3d256d2f89b`）。
   - 全盘（`/workspace`、`/home`、`/tmp`、`/opt`、`/srv` 等）查找 `md/` 目录、`后端评审报告*`、`.bundle`：**未发现任何含 `.git` 的 `md/` 目录，未发现 `后端评审报告-2026-12-25.md` 文件**。
   - `/home/trae`（同用户跨沙箱共享持久盘）仅有 `.cache`、`.config`、`.gitconfig`、`.npm`、`cold-team`、`go`，无 `md/`；`cold-team` 下仅有迭代计划与并行 PM 新建的空目录 `iteration/pmo-d1-d2`。
2. **主仓 Git 历史（重要安全发现）**：
   - 当前公开仓库 `https://github.com/Rick-C173/woodpecker` 的 `.gitignore`（第 31–32 行）确实忽略 `md/`，注释写明“`md/` 目录由其自身 git 仓库管理（本地版本控制，不推远程）”。
   - **但在 2026-11-24，`md/` 下曾有 10 个文件被提交进主仓历史**：`md/PRD.md`、`md/API设计.md`、`md/openapi.json`、`md/代码审查报告-2026-11-24.md`、`md/回归报告-2026-11-24.md`、`md/开发计划.md`、`md/技术选型.md`、`md/数据库设计.md`、`md/测试执行记录-2026-11-24.md`、`md/调参笔记.md`；相关提交为 `2be8306d72a64cd7829a244c0cabe82f628e8195`、`6fc49866927f722ba310dbd1b84f938b324b8fda`，随后在 `272abb3daa54389757ad9d71e8d148ad36b9c36e`（`chore(gitignore): 将 md 目录排除出版本控制`）中移除。
   - 因为主仓在 GitHub 上是 **公开仓库（`private=false, visibility=public`）**，上述 10 个历史版本文件**至今仍可从公开 Git 历史拉取**（含公开 commit hash）。这是历史既成事实；按 G-01 纪律本任务**不改写公开历史、不强推**，立即上报 PM / Arc / 安全负责人评估是否含仍需保护的敏感信息及是否启动历史清理/密钥轮换专项。
   - 计划提到的 `md/后端评审报告-2026-12-25.md`（以及 `md/前端架构设计.md` 等 2026-11-24 之后的本地文档）**不在主仓任何提交历史中**——`md/后端评审报告-2026-12-25.md` 确为未入库私有文件（P3-8 子项来源），与计划描述一致。
3. **仓库内跟踪的两个 git bundle（非 `md/` 备份）**：
   - `bundle/woodpecker-dev.bundle`（2,219,365 字节）只含 `refs/heads/dev = 13a2d08cee15dd9fc50c8f39a457990475067ad8`；
   - 根目录 `woodpecker-dev.bundle`（4,877,708 字节，仅在 `dev`）只含 `refs/heads/dev = dace44ec9868fee8b148a982f6a2ee2351caad7f`；
   - 两者 `HEAD/dev` 都是 `origin/dev`（`748218c`）的祖先，属于主仓代码 bundle，**不包含 `md/` 目录或 `md/` 独立仓的引用**，不能当作 `md/` 私有备份（G-01 归档它们时也不能替代 `md/` 备份）。

## 2. 指定的私有备份位置（候选与落盘路径）

| 层级 | 位置 | 权限与隔离属性 | 当前内容状态 |
|---|---|---|---|
| 跨沙箱私有暂存/镜像接收目录（团队内） | `/home/trae/cold-team/private-backup/md/` | 目录权限 `0700`（属主 `trae`）；位于 `/home/trae` 持久盘，仅存同 Team 空间同用户沙箱可见，不进公开 Git 工作区 | **空目录（仅放 `STATUS-BLOCKED.txt` 明确标记“尚无真实备份”）**，防止有人看到目录存在就误以为已备份 |
| 私有运维交接卡目录 | `/home/trae/cold-team/ops-private/` | 目录 `0700`，文件 `0600` | 存有本说明的私有副本与《环境交接卡》私有副本 |
| 受控私有 Git 远端（首选正式异地远端） | **待仓库 owner `Rick-C173` 创建的独立私有仓库**（例如 `Rick-C173/woodpecker-md-private`，名称仅为建议） | 必须经 `md_backup.py check-private-remote --remote <URL>` 验证 `gh api repos/<owner>/<repo> --jq .private` 返回 **`true`** 才允许 push | **未创建（无 GitHub 凭据）**。创建后 URL 由 Arc/PM 回填到计划 §11.3 “私有文档与 P3-8 决策表位置” |

> **为什么不推荐直接把 `md/` 只传到 `/home/trae` 就宣布闭环**：`/home/trae` 解决了跨沙箱持久化，但不是独立的异地远端（与维护者工作站不在同一故障域时可互为补充，但它本身也在团队基础设施内），且“受控私有远端”通常指带独立 ACL 的私有 Git 远端/私有加密对象存储。最佳方案是“私有 Git 远端（`private=true`，或私有内网 Git 服务白名单）+ 本工具生成的加密归档异地副本”双保险。

## 3. 维护者本机 5 分钟闭环操作（在持有真实 `md/` 的电脑上执行）

前置：本机有 `python3`、`openssl`、`git`、已登录有权限 `gh`（若用 GitHub 私有远端）。

```bash
# 假设真实私有目录在 ~/woodpecker-md/md （替换为维护者实际路径）
export REAL_MD=/path/to/real/md

# 0) 如果准备推私有 Git 远端，先做防误推检查（以下命令会直接拒绝公开主仓和非私有仓库）
python3 md_backup.py check-private-remote --remote https://github.com/<Owner>/<PrivateRepo>.git

# 1) 在密码管理器中生成强随机备份口令，写入 0600 文件（口令不进命令行明文参数、不进 git）
umask 077
openssl rand -hex 24 > /tmp/md-backup.pass
chmod 600 /tmp/md-backup.pass

# 2) 生成 AES-256 加密归档 + SHA-256 清单，并自动解密到临时目录恢复、逐文件校验 SHA-256 与 git fsck
python3 md_backup.py create --src "$REAL_MD" --dest /tmp/md-backup-out --passphrase-file /tmp/md-backup.pass
# 成功标志：最后一行输出 BACKUP_CREATE_AND_VERIFY_PASS（失败则非零退出）

# 3) 交付两份副本（密文与口令必须走不同通道分开保管！）：
#    A. 加密归档 *.tar.enc + *.manifest.json 拷贝到团队受控私有备份位置（如 /home/trae/cold-team/private-backup/md/）或私有加密对象存储；
#    B. 若推私有 git 远端：只在步骤 0 check-private-remote 通过（private=true）后才允许
#         cd "$REAL_MD" && git remote add private-backup <私有仓库URL> && git push private-backup --all
#       注意：git push 只包含已 commit 内容！未 commit 文件必须先在私有 md 仓 commit，或者依赖步骤 A 的全目录加密归档（它包含未跟踪文件）。
#    C. 口令写入团队密码管理器（ACL 仅限 Arc/PM/安全负责人），随后删除临时口令文件 rm -f /tmp/md-backup.pass。

# 4) 异地可用性验证（在另一台机器或运维沙箱上执行，把结果回填到 §4）：
python3 md_backup.py verify --archive <归档.tar.enc> --manifest <对应.manifest.json> --passphrase-file <安全取回的口令文件>
# 预期 JSON 输出 verify_pass=true、sha256_mismatches_count=0、git_fsck_ok=true
```

## 4. 回填给 PM/Arc 的位置记录（无私有信息可放公开文档，敏感 URL 仅放私有交接卡）

- 私有备份位置（候选接收槽）：`/home/trae/cold-team/private-backup/md/`（当前 `STATUS-BLOCKED.txt` 明确标记未完成）
- 私有远端 Git URL：`<待仓库 owner 提供并通过 check-private-remote 验证 private=true 后回填，勿填公开 woodpecker 仓>`
- 加密归档密文 SHA-256（只填哈希，不填口令/文件内容）：`<待真实 create 后由运维回填 manifest 中 archive_ciphertext_sha256>`
- 最近一次恢复验证结论与日期：`<工具已在合成样本 13/13 验证；真实归档待 verify_pass=true 后由维护者与运维双签>`
- 负责升级路径：若 D2 12:00 前维护者未响应，由 Arc 按 G-02 §10.1 升级给仓库 owner `Rick-C173`（与 P3-8 原文提取阻塞同源：两者都卡在私有 `md/后端评审报告-2026-12-25.md` 持有人手上，建议合并一次协调会解决，同时消除 P3-8 提取与备份两处阻塞）。
