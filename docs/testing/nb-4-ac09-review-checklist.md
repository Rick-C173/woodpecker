# NB-4 AC-09 独立复核清单（对照 Ops `alerts.yml` / `alerts_test.yml`）

> 依据规格 `r2-feature-candidates-and-next-increment.md` §4.6（告警规则总表 11 条、求值与外发架构）与 §4.7 **AC-09**（Go/No-Go 门禁）。
> 用途：供 QA 在 Ops（PR-5 / WP-D）提交 `deploy/monitoring/alerts.yml`（当前已存在旧版，计划更新）与 `deploy/monitoring/alerts_test.yml`（**计划中，尚未创建**；若放 `tests/` 下对应规则测试文件，按实际路径记录）后进行**独立复核**。
> 边界：本清单是独立检查表，**不修改 Ops 的 `alerts.yml` / `alerts_test.yml` 同一文件**。下文所有复核勾选框 `- [ ]` 均保持未勾选，待 Ops 提交文件后在实际执行环境中逐项打勾并附证据；不得把基准自检结果当成 Ops 提交文件的复核通过。
> 相关文档：[nb-4-ac-matrix.md](nb-4-ac-matrix.md)（AC 总追溯矩阵，AC-09/AC-10 状态与阻塞项见其对应章节）。

---

## 0. 当前复核结论与已完成的基准工具自检

### 0.1 对 Ops 文件的当前结论：**未复核 / 阻塞（不通过门禁）**

- `origin/dev` 当前 `deploy/monitoring/alerts.yml` 仍是旧 5 条规则（含将被替代的 `WoodpeckerIngestRetriesPiling`、`WoodpeckerLLMErrors`），`deploy/monitoring/alerts_test.yml` **不存在**，CI 中也尚无 `promtool test rules` 步骤。
- 因此 AC-09 当前状态为 **`阻塞（Dep）`（见追溯矩阵）**，本文所有针对 Ops 文件的 `- [ ]` 项均未执行、未勾选。

### 0.2 已完成的参考断言基准自检（被测对象是 §4.6 建议 YAML，不是 Ops 文件）

为确保证本清单给出的参考数值、`eval_time`、预期标签是可执行且真正能抓 bug 的（而不是纸上谈兵或假通过），QA 在准备阶段做了以下**真实 promtool 执行与变异注入验证**：

| 项目 | 实测值 / 结果 |
|---|---|
| 基准规则文件 | 从规格 §4.6 `yaml` 代码块逐字提取的 11 条建议规则（101 行） |
| 基准规则文件 sha256 | `bf7b94011720778549d2b14584262de03c4c1780838b4c0c824554e59dc228b7` |
| promtool 版本与来源 | 官方 Prometheus release `v2.55.1` 自带 `promtool`（linux/amd64，version `2.55.1`，revision `6d7569113f1ca814f1e149f74176656540043b8d`，go1.23.2；与当前监控 compose 的 `prom/prometheus:v2.55.1` tag 对应） |
| `promtool check rules` | 输出 `SUCCESS: 11 rules found`，退出码 **0** |
| 参考测试块规模 | 共 **60 个测试块**：11 条规则 × 3 个基础块（B1 阈值内 / B2 `<for` / B3 `>=for`）= **33 块** + 5 组专项及其防绕过对照 **21 块** + 附加精确样本/标签保护边界 **6 块** |
| `promtool test rules`（基准自检） | 在统一 `interval: 30s` 与顶层 `evaluation_interval: 30s` 下运行 60 个块：**输出 `SUCCESS`，退出码 0**，且 stderr/stdout 无 `no file match pattern`；同样文件以 `rule_files: [alerts.yml]` 同目录相对路径挂载模拟布局复跑通过（附录 B 文件 `sha256 = ae92b11c7303986a90f3969a90f5a6b2bcf3ee2dc969b2cde7edb8291eba914c`） |
| 变异注入验证（反向证明测试能抓错） | 向基准规则注入 **57 个**独立缺陷变异，**57/57 全部被本清单对应参考断言或语法门禁检出失败（杀死率 100%，存活 0）**；详见 §6 变异明细 |

**再次强调**：以上仅证明「参考断言与 §4.6 基准表达式自洽且有效」，**绝不表示 Ops 后续提交的 `alerts.yml` / `alerts_test.yml` 已通过验收**。若 Ops 按 §4.6 说明调整了试点比例阈值（如把 `0.2` 调成其它初值），`severity` 与 `for` 仍须与 §4.6 一致（AC-09 硬口径），而 B1/B3 的比例数值需按 Ops 最终确认的阈值等比换算并在复核记录注明调整依据。

---

## 1. 第 0 组：环境、命令、镜像一致性与 CI 门禁一票否决检查（先过这关再核用例）

以下任何一项不满足，AC-09 直接判不通过，无需继续核对用例细节：

- [ ] **G0-01 测试目标文件存在且不被覆盖**：确认存在更新后的 `deploy/monitoring/alerts.yml`（规格首选 `alerts_test.yml` 与规则同目录；若 Ops 把测试放在 `tests/` 下，记录实际路径并在下面对应调整挂载路径与 `rule_files`）。本 QA 复核过程只在临时目录做交叉测试副本，绝不改写 Ops 提交的文件。
- [ ] **G0-02 `promtool` 镜像与监控 Compose 完全同 tag/digest**：读取 [docker-compose.monitoring.yml](../../docker-compose.monitoring.yml) 中 `prometheus` 的 `image`（当前 `prom/prometheus:v2.55.1`，若 PR-5 锁定 digest 以锁定值为准），确认运行 `promtool check/test rules` 用的是**同一个镜像引用**（同一 tag 与 digest，不能测试用 v2.55.1 而部署用另一大版本导致语法/函数行为不一致）。执行 `--version` 留档。
- [ ] **G0-03 容器挂载路径参数顺序写对且只读**：挂载源用绝对仓库路径 `$PWD/deploy/monitoring` 到容器 `/mnt:ro`；`--entrypoint promtool` 放在镜像名之前，镜像名之后才接子命令参数（`check rules /mnt/alerts.yml` 或 `test rules /mnt/alerts_test.yml`），不要误写成 `docker run ... prom/prometheus ... promtool test rules`（镜像自带 entrypoint 导致参数错位）。例如：
  ```bash
  PROM_IMAGE="prom/prometheus:v2.55.1"  # 必须与 docker-compose.monitoring.yml 完全一致
  docker run --rm --entrypoint promtool -v "$PWD/deploy/monitoring:/mnt:ro" "$PROM_IMAGE" --version
  docker run --rm --entrypoint promtool -v "$PWD/deploy/monitoring:/mnt:ro" "$PROM_IMAGE" check rules /mnt/alerts.yml
  docker run --rm --entrypoint promtool -v "$PWD/deploy/monitoring:/mnt:ro" "$PROM_IMAGE" test rules /mnt/alerts_test.yml
  ```
  若 `alerts_test.yml` 位于 `tests/` 下，增加 `-v "$PWD/tests/...:/tests:ro"` 并把执行参数写为 `/tests/<实际文件>.yml`，同时确保测试内 `rule_files` 指向 `/mnt/alerts.yml` 等容器内真实存在的路径。
- [ ] **G0-04 `check rules` 输出规则数恰为 11**：`check rules` 退出码为 0，且输出包含 `SUCCESS: 11 rules found`（实测 v2.55.1 格式如此）。若输出 `12 rules found` 或 `5 rules found` 均不通过。核对旧规则去向：§4.6 明确 `WoodpeckerIngestRetriesPiling`、`WoodpeckerLLMErrors` 被新规则**替代**（不能新旧并存重复告警）；旧 `WoodpeckerHighLatency` 不在 §4.6 的 11 条总表内，若 Ops 保留它导致总数 12，须由 Pdm 书面确认口径并调整 AC 基准说明，否则按 11 条门禁不通过。
- [ ] **G0-05 严防「规则未加载却假绿」**：`test rules` 的完整 stdout/stderr 中**严禁出现** `no file match pattern`（QA 实测：当 `rule_files` 无文件匹配时，promtool 只打印该 WARNING 但仍可能输出 `SUCCESS` 且退出码为 0——如果测试只写 `exp_alerts: []` 就会 0 规则加载假绿！）；检查 `rule_files` 写法正确（同目录部署推荐写 `alerts.yml`——promtool 相对路径按**测试 YAML 所在目录**解析而非当前工作目录；或写容器内绝对路径 `/mnt/alerts.yml`）。不能只用 `exit 0` 一个条件判断通过。
- [ ] **G0-06 `test rules` 退出码为 0 且无管道吞码**：不使用 `promtool ... | grep ...` 后不设置 `pipefail` 的写法（管道退出码会变成 `grep` 的退出码）；CI 脚本若用 `set -e` 或显式判断 rc，失败必须使 job 失败。
- [ ] **G0-07 CI 无 `continue-on-error`、无自动重跑洗绿**：检查 [.github/workflows/ci.yml](../../.github/workflows/ci.yml) 及任何新增 workflow 文件中 AC-09 对应 job/step：无 `continue-on-error: true`（job 级或 step 级都没有）、无 `if: always() && ...` 吞掉失败、无 `nick-fields/retry` 等自动重跑 action 或 shell `for` 重试循环。PR 分支保护/必需检查按仓库 ruleset 配置，QA 不改 ruleset。
- [ ] **G0-08 测试管线负向自检（证明测试连上了真实规则）**：在**临时目录副本**中把某个必 firing 用例（如附录 B 的 `APITargetDown` B3）的 `exp_alerts` 故意改为 `[]` 再跑一次 `promtool test rules`，必须返回**非零退出码**；随后丢弃临时副本（绝不留在提交中）。若改错预期仍然是 `SUCCESS`/exit 0，说明测试根本没执行到规则，直接判失败。
- [ ] **G0-09 静态注解与标签元数据预检**：运行附录 A 提供的零依赖 Python 脚本（或等价 Go/脚本检查）辅助确认：11 条规则 `severity` 与 §4.6 完全一致、`for` 与 §4.6 完全一致、`summary`/`description` 非空，测试 firing 断言的 `exp_annotations` 没有偷懒写成 `{}` 且每项都含非空 `summary` 与 `description`，每条规则 `alertname` 断言次数 ≥3。（注：附录 A 脚本要求 `exp_annotations` 使用块式 YAML 写法；若 Ops 用行内 `{...}` map 写法，以真实 `promtool` 精确匹配结果为准并核对值非空。）
- [ ] **G0-10 生产加载链路一致**：`deploy/monitoring/prometheus.yml` 的 `rule_files` 包含正式 `alerts.yml` 的挂载路径，且 compose 把同一份 `alerts.yml` 只读挂进 Prometheus（联动 AC-10 一字不改挂载 sha256 校验与 `prometheus.yml` `alerting` 配置）。

---

## 2. 实测确认的 `promtool` 行为与测试防假通过规则（复核测试文件写法时逐条对照）

以下均为 QA 用真实 `promtool v2.55.1` 反复实验确认的行为，审查 Ops `alerts_test.yml` 时用来识别「看起来有测试、实际测不住」的写法：

1. **`exp_labels` / `exp_annotations` 是全集合精确匹配，不是子集匹配**：promtool 会自动把 `alertname` 补进期望标签，但其余标签（如 `job`、`instance`、`stage`、`outcome` 等）必须在 `exp_labels` 写全；注解若规则里有 `summary` 和 `description` 两个键，`exp_annotations` 只写 `summary` 会失败，写 `{}` 也会失败，必须两个键值都写全且字符串完全一致。
   - 由此推导「`summary`/`description` 非空」的可执行检查：测试中写与 `alerts.yml` 完全一致的**非空字符串**，promtool 就会强制保证实际发出的注解非空且准确；QA 再核对 `alerts.yml` 本身这两个字符串非空白（防两边同时写空串）。
   - 测试输入 label 尽量精简（例如给 `up` 写 `up{job="woodpecker"}` 而不加多余 `instance` 除非专门测 `instance`），这样 `exp_labels` 可预测，也不会因漏写意外标签而假红。但注意：**若输入有序列标签（如 `stage`），firing 预期 `exp_labels` 必须包含该标签**，若 Ops 为了省事在 `input_series` 故意不带 `stage` 测试 `LLMStageFailureRatio`，那就测不出 `stage` 标签是否正确——故 G3 强制要求序列带 `stage` 且预期带 `stage`。
2. **顶层 `evaluation_interval` 默认是 `1m`，不等于块内 `interval`**：实测只写 `interval: 10s` 而不写顶层 `evaluation_interval` 时，规则组按 60s 间隔求值，`time()` 返回的是最近一次组求值时刻（如 `eval_time: 200s` 时 `time()` 实测约为 `180`），且 `< for` 的断言落在非求值 tick 上读的是上一次求值状态，可能把违反 `for` 的规则误判为不 firing。**复核要求**：测试文件顶层显式声明 `evaluation_interval` 并与采样 `interval` 对齐（本清单统一 `30s`/`30s`），所有 `eval_time` 都取该间隔的整数倍 tick 值。
3. **`for` 计时边界**：条件持续为真时，`for: 1m` 在条件首次成立后第 **60s（含）** firing，`t < activeAt + for` 不 firing（实测 `t=50s,59s` 为 False，`t=60s` 起为 True）；`activeAt` 是序列值首次满足表达式的时间点（例如 `values` 第 0 项正常、第 1 项越界时，`activeAt` 从第 1 项时间起算而非 `t=0`）。B2 `< for` 断言必须确保该时刻条件本身已经满足、只是持续时间未满 `for`（见第 5 条防非空转检查）。
4. **浮点边界与窗口预热（本清单已实测踩坑修正）**：
   - `rate`/`increase` 有外推与浮点舍入：不能心算以为 `0.2/(0.2+9.8)` 在 PromQL 里恒精确等于字面量 `0.2`。实测在 `interval=30s` 下，`R(2)` 与 `R(8)` 在部分早期窗口 `ratio` 为 `0.1999999999994`（略小于 `0.2`）；而本清单选出的精确输入（Rerank/QA/LLM 用 `R(1)` 与 `R(4)`、HTTP5xx 用 `R(10)` 与 `R(490)`）经 PromQL `== 0.2` / `== 0.02` 验证在稳定窗口精确相等。因此**只有用这组经实测确认的输入才能杀死 `>` 被改成 `>=` 的变异**（第一轮用普通心算数值时 4 个 `>=` 变异存活，换成精确输入并推后断言时刻后才 100% 杀死）。
   - 精确等阈值的「不 firing」断言时刻必须足够晚（本清单 B1 统一在 **`30m`、`31m`**）：因为窗口预热期 `rate` 比值波动和 `for` 起点推迟会导致规则在 `for+1m` 时甚至还没满 `for`，过早断言「不 firing」会让 `>=` 变异因「还没满 `for`」而假通过。复核 Ops 测试时若发现 B1 的 `eval_time` 离 `for` 太近（例如 `for:10m` 却只在 `11m` 断言一次不 firing），要警惕该测试可能根本没验证到阈值比较符。
5. **防「被无关子条件提前挡住的假不触发」（vacuity / 空转断言）**：
   - 一条「预期不 firing」用例必须是因为它**所要测试的那个条件维度不满足**而不触发，而不是顺带没满足另一个无关门槛。具体必查三处：
     - `QABusinessFailure` 测「大量 `cancelled` 不触发」时，必须让非取消样本 `increase` **已 ≥20**（本清单 G2a 额外给了 `grounded_done` 斜坡），否则把 `cancelled` 错加进分子时，也会因分母样本 `<20` 而不触发，抓不出分子污染；
     - `RerankDegraded` 测「大量 `unconfigured` 而 `failed=0` 不触发」时，同理给足 `applied` 样本使样本门 ≥10 打开（G1a），并加 G1d 验证分母稀释边界；
     - 测比例/样本双门规则（`IngestFailureBurst`）时，把「比例不达标但数量达标」与「数量不达标但比例达标」拆开各写一条不触发用例（G4b2、G4b3），否则一个测试只改一个变量时另一个门还关着，删掉一个门也测不出来。
6. **`input_series` 值的记法与文件内嵌数据**：`values` 是空格分隔的数值字符串，在测试 YAML 中用单引号包裹（避免特殊字符转义），长度要覆盖到最大 `eval_time`（本清单统一给 400 个采样点 = 12000s > 最大断言时刻 1860s，富余充足）。

### 值记法速查（下文所有 B1/B2/B3 与专项参数均使用这三类简写，附录 B 给出展开后的完整 YAML）

- `C(v)`：常量序列，400 个值全为 `v`。在 YAML 中使用 promtool 官方缩写 `values: 'v x399'`（首值加 399 次重复 = 400 个值）。
- `R(d)`：Counter 线性斜坡（`0, d, 2d, ...`，共 400 个值）。在 YAML 中使用 promtool 官方缩写 `values: '0+d x399'`（如 `d=0.5` 写 `'0+0.5x399'`）。在 `interval: 30s`、`evaluation_interval: 30s` 下，`[10m]` 的 `increase` = `20*d`、`[5m]` 为 `10*d`、`[30m]` 为 `60*d`。注意不要用四舍五入展开值替代线性表达式后直接假设浮点完全相等，边界用例已按该官方缩写原样通过 promtool 验证。
- `T(off)`：时间戳斜坡，`values` 第 `i` 个值 = `30*i + off`。在 YAML 中使用 `values: '<off>+30x399'`（例如 `off=-60` 写 `'-60+30x399'`）。因为测试 `time()` 在该 tick 等于 `30*i`，所以 `time() - ts = -off`（例如 `T(-60)` 使 `time() - ts = 60` 精确等阈值；`T(0)` 表示与当前时间同步的最新时间戳）。
- 统一全局设置（附录 B 第 1～4 行）：`evaluation_interval: 30s`，每个 test block `interval: 30s`。所有 firing 断言的 `exp_annotations` 均写全 `summary` 与 `description` 且字符串逐字等于 `alerts.yml` 对应规则的非空注解（正文中简写「`annotations` 全量精确匹配」，完整字符串见附录 B）。所有 firing 断言中 `alertname` 等于对应规则名（promtool 自动补入期望标签，写上 `alertname` 也完全兼容）。

---

## 3. 11 条规则逐条复核：表达式契约 + 每规则 3 类断言（每条规则 ≥3 测试块）

下面每条规则均按 **3 个独立测试块**（B1、B2、B3，满足 AC-09「每条至少 3 个测试块或断言点」）给出参考参数，并全部通过真实 `promtool` 运行与变异杀伤验证。复核 Ops 测试文件时：既检查 Ops 自写的 `alerts_test.yml` 是否真实覆盖了等价语义（允许写法/数值形式不同，但必须能独立满足 §1 防假绿条件与三类语义），也建议用 **§7 的 QA 独立交叉测试法** 直接拿附录 B 测试集跑 Ops 的 `alerts.yml`。

### 3.1 `WoodpeckerAPITargetDown`（`for: 1m`，`severity: critical`）

- [ ] **WoodpeckerAPITargetDown-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `up{job="woodpecker"} == 0`，`for: 1m`，`severity: critical`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：核对 `job="woodpecker"` 与 `deploy/monitoring/prometheus.yml` 的 `job_name: woodpecker` 完全一致（写错 job 名会让 `up{job=...}` 恒空而永远不告警）。firing 标签含 `job`（及输入序列自带的 `instance` 等标签），测试 `exp_labels` 必须写全。
  - 专项/附加联动：额外关联：wrong-job-matcher 变异已验证 B1 可杀死错误 job 名实现。
- [ ] **WoodpeckerAPITargetDown-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `up{job="woodpecker"}=C(1)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerAPITargetDown-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `up{job="woodpecker"}=C(0)`
  - 断言时刻与预期：`0m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerAPITargetDown-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `up{job="woodpecker"}=C(0)`
  - 断言时刻与预期：`1m` firing（job=woodpecker, severity=critical）；`2m` firing（job=woodpecker, severity=critical）（`exp_annotations` 全量精确匹配且非空）。

### 3.2 `WoodpeckerQueueMetricsStale`（`for: 1m`，`severity: warning`）

- [ ] **WoodpeckerQueueMetricsStale-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `time() - woodpecker_queue_metrics_last_success_timestamp_seconds > 60`，`for: 1m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：比较符为严格 `> 60`（不是 `>= 60`）；输入无额外 label 时 firing `exp_labels` 只需 `severity: warning`。
  - 专项/附加联动：另见专项组 G5（时间戳为 0 持续超 `for` 时 firing、时间戳为 `now()` 时不 firing）。
- [ ] **WoodpeckerQueueMetricsStale-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_queue_metrics_last_success_timestamp_seconds=T(-60)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerQueueMetricsStale-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_queue_metrics_last_success_timestamp_seconds=C(-120)`
  - 断言时刻与预期：`0m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerQueueMetricsStale-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_queue_metrics_last_success_timestamp_seconds=C(-120)`
  - 断言时刻与预期：`1m` firing（severity=warning）；`2m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.3 `WoodpeckerIngestMetricsStale`（`for: 2m`，`severity: warning`）

- [ ] **WoodpeckerIngestMetricsStale-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `time() - woodpecker_ingest_metrics_last_success_timestamp_seconds > 90`，`for: 2m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：比较符为严格 `> 90`（不是 `>= 90`），`for` 为 `2m`（`for` 与阈值共同决定最短触发墙钟 90s+120s）。输入无额外 label 时 `exp_labels` 只需 `severity: warning`。
  - 专项/附加联动：另见专项组 G5（时间戳为 0 与 `now()` 用例）及 AC-08 注入时长勘误（`nb-4-ac-matrix.md` `OBS-RISK-03`）。
- [ ] **WoodpeckerIngestMetricsStale-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_ingest_metrics_last_success_timestamp_seconds=T(-90)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestMetricsStale-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_ingest_metrics_last_success_timestamp_seconds=C(-200)`
  - 断言时刻与预期：`1m` 不 firing；`1m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestMetricsStale-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_ingest_metrics_last_success_timestamp_seconds=C(-200)`
  - 断言时刻与预期：`2m` firing（severity=warning）；`3m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.4 `WoodpeckerIngestQueueBacklog`（`for: 10m`，`severity: warning`）

- [ ] **WoodpeckerIngestQueueBacklog-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `max(woodpecker_asynq_queue_tasks{state="pending"}) > 50 or max(woodpecker_ingest_backlog_age_seconds) > 600`，`for: 10m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：必须是 `or`（两条件任一满足即可），两个阈值均为严格 `>`（50 与 600）。两个 `max(...)` 均未带 `by (...)`，会丢弃原 metric 标签，因此 firing 只有 `severity`（及自动 `alertname`），测试 `exp_labels` 不应要求 `state`。若 Ops 改为 `max by (...)`，需核对是否产生多条不同标签告警并同步精确测试标签。
  - 专项/附加联动：另见专项组 G4 的 OR 两分支独立触发（G4c/G4d）与双边界组合（B1）。
- [ ] **WoodpeckerIngestQueueBacklog-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_asynq_queue_tasks{state="pending"}=C(50)`
    - `woodpecker_ingest_backlog_age_seconds=C(600)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestQueueBacklog-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_asynq_queue_tasks{state="pending"}=C(60)`
  - 断言时刻与预期：`9m` 不 firing；`9m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestQueueBacklog-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_asynq_queue_tasks{state="pending"}=C(60)`
  - 断言时刻与预期：`10m` firing（severity=warning）；`11m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.5 `WoodpeckerIngestFailureBurst`（`for: 5m`，`severity: warning`）

- [ ] **WoodpeckerIngestFailureBurst-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `((sum(failed) / clamp_min(sum(failed|success), 1)) > 0.5) and (sum(failed) >= 3)`（gauge 名 `woodpecker_ingest_finished_tasks_window{window="15m",result=...}`），`for: 5m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：直接对 gauge 求 `sum`（**严禁 `rate()` 套 gauge**）；窗口标签 `{window="15m", result=...}` 必须精确匹配；比例严格 `> 0.5` 且绝对失败数 `>= 3`（两个条件 `and` 缺一不可）；`clamp_min(..., 1)` 防除零。`sum` 无 `by` → `exp_labels` 只写 `severity: warning`。多 API 副本下 `sum` 对绝对门限 `>=3` 的影响见矩阵 `OBS-RISK-04`（需评审记录，不在此私自改公式）。
  - 专项/附加联动：另见专项组 G4（G4a/G4b/G4b2/G4b3）及 B1 比例 `0.5` 等值边界。
- [ ] **WoodpeckerIngestFailureBurst-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(3)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(3)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestFailureBurst-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(4)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(2)`
  - 断言时刻与预期：`4m` 不 firing；`4m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestFailureBurst-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(4)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(2)`
  - 断言时刻与预期：`5m` firing（severity=warning）；`6m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.6 `WoodpeckerIngestTasksStuck`（`for: 10m`，`severity: warning`）

- [ ] **WoodpeckerIngestTasksStuck-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `woodpecker_ingest_stale_running_tasks > 0`，`for: 10m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：严格 `> 0`，`for: 10m`。测试输入只给指标名（不带额外 label）时 `exp_labels` 只写 `severity: warning`；若输入带业务 label 则 `exp_labels` 需对应写全。
  - 专项/附加联动：验证采集器上报的僵尸候选数被正确用于告警（与 AC-07/AC-08 联动）。
- [ ] **WoodpeckerIngestTasksStuck-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_ingest_stale_running_tasks=C(0)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestTasksStuck-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_ingest_stale_running_tasks=C(1)`
  - 断言时刻与预期：`9m` 不 firing；`9m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerIngestTasksStuck-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_ingest_stale_running_tasks=C(1)`
  - 断言时刻与预期：`10m` firing（severity=warning）；`11m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.7 `WoodpeckerLLMStageFailureRatio`（`for: 10m`，`severity: warning`）

- [ ] **WoodpeckerLLMStageFailureRatio-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `((sum by (stage) (rate(stage_calls{stage=~"llm_chat|llm_embed",outcome=~"error|timeout"}[10m])) / on(stage) clamp_min(sum by (stage) (rate(stage_calls{stage=~"llm_chat|llm_embed"}[10m])), 0.001)) > 0.2) and on(stage) (sum by (stage) (increase(stage_calls{...}[10m])) >= 20)`，`for: 10m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：窗口统一为 `[10m]`；分子 `outcome=~"error|timeout"`（必须含 `timeout`）、阶段正则 `stage=~"llm_chat|llm_embed"`；`sum by (stage)` 与 `on(stage)` 同时存在（不能漏掉分组而跨模型阶段混算平均）；分母为全部 outcome 的该阶段调用（含 `success`/`cancelled` 等）且加 `clamp_min(..., 0.001)`；比例严格 `> 0.2` 且各阶段 `increase >= 20`（`and on(stage)`）；firing 必须保留 `stage` label。
  - 专项/附加联动：另见专项组 G3（G3a～G3d）与附加边界 X5/X6（`increase` 精确 19 / 20）。
- [ ] **WoodpeckerLLMStageFailureRatio-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}=R(1)`
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(4)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
  - 参数说明：精确浮点边界：比例 == 0.2（na=1.0/step, nb=4.0/step，PromQL 实测 ratio == 阈值 为真而 > 阈值为假）
- [ ] **WoodpeckerLLMStageFailureRatio-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}=R(1)`
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(1)`
  - 断言时刻与预期：`14m` 不 firing；`14m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerLLMStageFailureRatio-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}=R(1)`
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(1)`
  - 断言时刻与预期：`15m` firing（severity=warning, stage=llm_chat）；`16m` firing（severity=warning, stage=llm_chat）（`exp_annotations` 全量精确匹配且非空）。

### 3.8 `WoodpeckerRerankDegraded`（`for: 10m`，`severity: warning`）

- [ ] **WoodpeckerRerankDegraded-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `((sum(rate(rerank{outcome="failed"}[10m])) / clamp_min(sum(rate(rerank{outcome=~"applied|failed"}[10m])), 0.001)) > 0.2) and (sum(increase(rerank{outcome=~"applied|failed"}[10m])) >= 10)`，`for: 10m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：窗口 `[10m]`；分子 `outcome="failed"`，分母 `outcome=~"applied|failed"`（**严禁包含 `unconfigured`**，分子同理）；比例严格 `> 0.2` 且 `applied+failed` 样本 `increase >= 10`（`and` 两条件）；`sum` 无 `by` → `exp_labels` 只写 `severity: warning`。
  - 专项/附加联动：另见专项组 G1（G1a～G1d）。
- [ ] **WoodpeckerRerankDegraded-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="failed"}=R(1)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(4)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
  - 参数说明：精确浮点边界：比例 == 0.2（na=1.0/step, nb=4.0/step，PromQL 实测 ratio == 阈值 为真而 > 阈值为假）
- [ ] **WoodpeckerRerankDegraded-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="failed"}=R(1.5)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(3.5)`
  - 断言时刻与预期：`10m` 不 firing；`10m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerRerankDegraded-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="failed"}=R(1.5)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(3.5)`
  - 断言时刻与预期：`11m` firing（severity=warning）；`12m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.9 `WoodpeckerQABusinessFailure`（`for: 5m`，`severity: warning`）

- [ ] **WoodpeckerQABusinessFailure-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `((sum(rate(qa{outcome="failed"}[10m])) / clamp_min(sum(rate(qa{outcome!="cancelled"}[10m])), 0.001)) > 0.2) and (sum(increase(qa{outcome!="cancelled"}[10m])) >= 20)`，`for: 5m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：窗口 `[10m]`；分子 `outcome="failed"`（不能把 `cancelled` 算入分子），分母 `outcome!="cancelled"`（必须排除取消）且样本下限 `increase(outcome!="cancelled"[10m]) >= 20`；比例严格 `> 0.2`；`for: 5m`；`exp_labels` 只写 `severity: warning`。
  - 专项/附加联动：另见专项组 G2（G2a～G2c）与附加边界 X4（`increase` 精确 20）。
- [ ] **WoodpeckerQABusinessFailure-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=R(1)`
    - `woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(4)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
  - 参数说明：精确浮点边界：比例 == 0.2（na=1.0/step, nb=4.0/step，PromQL 实测 ratio == 阈值 为真而 > 阈值为假）
- [ ] **WoodpeckerQABusinessFailure-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=R(1.5)`
    - `woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(3.5)`
  - 断言时刻与预期：`6m` 不 firing；`6m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerQABusinessFailure-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=R(1.5)`
    - `woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(3.5)`
  - 断言时刻与预期：`7m` firing（severity=warning）；`8m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.10 `WoodpeckerRetrievalZeroHitSpike`（`for: 15m`，`severity: warning`）

- [ ] **WoodpeckerRetrievalZeroHitSpike-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `((sum(rate(retrieval{result=~"zero_raw_candidates|zero_after_rerank_filter"}[30m])) / clamp_min(sum(rate(retrieval{result!="error"}[30m])), 0.001)) > 0.5) and (sum(increase(retrieval{result!="error"}[30m])) >= 20)`，`for: 15m`，`severity: warning`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：**`rate`/`increase` 窗口是 `[30m]`，而 `for` 是 `15m`——不要把窗口误写成 `for` 的 `15m`（反之亦然）**；分子必须同时包含 `zero_raw_candidates` 与 `zero_after_rerank_filter`；分母为 `result!="error"`（排除 `error`）且 `increase >= 20`；比例严格 `> 0.5`；`exp_labels` 只写 `severity: warning`。
  - 专项/附加联动：另见附加保护断言 X1（`error` 不得进分母稀释、`zero_after_rerank_filter` 计入分子）。
- [ ] **WoodpeckerRetrievalZeroHitSpike-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_retrieval_requests_total{result="zero_raw_candidates", source="search_page"}=R(5)`
    - `woodpecker_retrieval_requests_total{result="nonzero", source="search_page"}=R(5)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerRetrievalZeroHitSpike-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_retrieval_requests_total{result="zero_raw_candidates", source="search_page"}=R(1)`
    - `woodpecker_retrieval_requests_total{result="nonzero", source="search_page"}=R(0.5)`
  - 断言时刻与预期：`9m` 不 firing；`21m` 不 firing；`21m30s` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerRetrievalZeroHitSpike-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_retrieval_requests_total{result="zero_raw_candidates", source="search_page"}=R(1)`
    - `woodpecker_retrieval_requests_total{result="nonzero", source="search_page"}=R(0.5)`
  - 断言时刻与预期：`22m` firing（severity=warning）；`23m` firing（severity=warning）（`exp_annotations` 全量精确匹配且非空）。

### 3.11 `WoodpeckerHTTP5xx`（`for: 5m`，`severity: critical`）

- [ ] **WoodpeckerHTTP5xx-C 表达式、`for`、`severity` 与 `annotations` 契约核对**：`alerts.yml` 中 `expr` 为 `((sum(rate(http{status=~"5.."}[5m])) / clamp_min(sum(rate(http[5m])), 0.001)) > 0.02) and (sum(increase(http[5m])) >= 10)`，`for: 5m`，`severity: critical`，无 `for` 缺失（除规格无 `for` 的特殊规则外——11 条全部有 `for`），`summary` 与 `description` 非空且符合业务含义。
  - 核对细节：窗口 `[5m]`；分子 `status=~"5.."`（含 500/502/503 等所有 5xx），分母为全部 HTTP 请求 `woodpecker_http_requests_total`（无 status 过滤）加 `clamp_min(..., 0.001)`；比例严格 `> 0.02` 且 `increase >= 10`；`for: 5m`；`severity` 必须为 **`critical`**（其余多数规则是 warning，防复制粘贴改漏）；`exp_labels` 只写 `severity: critical`。
  - 专项/附加联动：另见附加保护断言 X2/X3（`increase` 最小请求量门 `[9,10)` 区间与精确 10 边界）。
- [ ] **WoodpeckerHTTP5xx-B1 阈值内/正常状态在 `for` 之后仍不 firing**
  - 测试意图：条件处于阈值内（比例等阈值、计数下限减一 `19` 等）持续远超 `for` 时间后断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_http_requests_total{status="500"}=R(10)`
    - `woodpecker_http_requests_total{status="200"}=R(490)`
  - 断言时刻与预期：`30m` 不 firing；`31m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
  - 参数说明：精确浮点边界：比例 == 0.02（na=10.0/step, nb=490.0/step，PromQL 实测 ratio == 阈值 为真而 > 阈值为假）
- [ ] **WoodpeckerHTTP5xx-B2 条件越阈值但持续 `< for` 不 firing**
  - 测试意图：序列从开始就处于越界状态，在持续时间严格 `< for` 的时刻断言 `exp_alerts: []`。
  - 输入 `input_series`：
    - `woodpecker_http_requests_total{status="500"}=R(0.4)`
    - `woodpecker_http_requests_total{status="200"}=R(9.6)`
  - 断言时刻与预期：`4m30s` 不 firing；`5m` 不 firing（`exp_annotations` 全量精确匹配且非空）。
- [ ] **WoodpeckerHTTP5xx-B3 条件越阈值且持续 `>= for` 时 firing**
  - 测试意图：持续时间达到/略超 `for` 后进入 firing，`alertname`、`severity` 与 §4.6 完全一致，`summary`/`description` 非空精确匹配。
  - 输入 `input_series`：
    - `woodpecker_http_requests_total{status="500"}=R(0.4)`
    - `woodpecker_http_requests_total{status="200"}=R(9.6)`
  - 断言时刻与预期：`5m30s` firing（severity=critical）；`6m30s` firing（severity=critical）（`exp_annotations` 全量精确匹配且非空）。

---

## 4. 5 组专项边界逐条复核清单（§4.7 AC-09 五个专项 bullet 逐条对应）

以下 5 组与规格 AC-09「额外专项边界用例必须通过」的 **5 个 bullet 一一对应**（规格文字里第 4、5 个 bullet 各包含两条规则），核对时不要把它们合并成模糊的一条。每条附真实 promtool 跑通的参考输入参数。

### 专项组 G1：`WoodpeckerRerankDegraded` 精排降级三态与样本边界（§4.7 专项第 1 条）

- 规格原文要求：① 只有大量 `unconfigured` 而 `failed=0` 时不 firing；② `failed` 占比 30% 但样本总数只有 5 次（`<10`）时不 firing；③ 样本 20 次且 `failed=6`（30%）满 `for` 时 firing。
- QA 加严复核点：①（G1a）必须同时给 `applied` 正常样本使 `(applied+failed)` 的 `increase` 越过 10（或另加一组无样本对照说明），否则即使把 `unconfigured` 错加进分子，只要样本门不足也会被下限假拦截；另配 G1d（`unconfigured` 极大而 `failed/(applied+failed)` 超阈值时仍必须 firing）专杀「分母误含 `unconfigured`」。

- [ ] **G1a-unconfigured-only**（作用于规则 `WoodpeckerRerankDegraded`）
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="unconfigured"}=R(50)`
    - `woodpecker_rerank_step_total{outcome="failed"}=C(0)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(1)`
  - 断言：`12m` 不 firing；`15m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
  - 设计理由：unconfigured 大量、failed=0，同时 applied 增量使 (applied+failed) increase>=10（避免被样本下限假拦截）
- [ ] **G1b-ratio30-samples5**（作用于规则 `WoodpeckerRerankDegraded`）
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="failed"}=R(0.075)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(0.175)`
  - 断言：`12m` 不 firing；`15m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G1c-samples20-failed6**（作用于规则 `WoodpeckerRerankDegraded`）
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="failed"}=R(0.3)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(0.7)`
  - 断言：`14m30s` 不 firing；`15m` firing（severity=warning）；`15m30s` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G1d-unconfigured-not-in-denominator**（作用于规则 `WoodpeckerRerankDegraded`）
  - 输入 `input_series`：
    - `woodpecker_rerank_step_total{outcome="failed"}=R(1.5)`
    - `woodpecker_rerank_step_total{outcome="applied"}=R(3.5)`
    - `woodpecker_rerank_step_total{outcome="unconfigured"}=R(100)`
  - 断言：`10m30s` 不 firing；`11m` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
  - 设计理由：unconfigured 极大但 failed/(applied+failed)=30% 仍应 firing（专杀分母误含 unconfigured）

### 专项组 G2：`WoodpeckerQABusinessFailure` 排除客户端取消（§4.7 专项第 2 条）

- 规格原文要求：① 大量 `cancelled`（`code="CLIENT_CANCEL"`）而 `failed=0` 时不 firing；② `failed` 比例高但样本 <20 时不 firing。
- QA 加严复核点：G2a 除 `failed=0` 外同时给足 `grounded_done`（非取消）样本使非取消 `increase >= 20`，确保断言是比例门在拦截而不是样本门在拦截；G2b 参考实现给精确 `increase=19`、错误比例 50%；另配 G2c（`cancelled` 海量但非取消 `failed` 比例 >20% 且样本足时必须 firing）专杀分母漏写 `outcome!="cancelled"`。

- [ ] **G2a-cancelled-only**（作用于规则 `WoodpeckerQABusinessFailure`）
  - 输入 `input_series`：
    - `woodpecker_qa_terminal_total{outcome="cancelled", code="CLIENT_CANCEL"}=R(500)`
    - `woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=C(0)`
    - `woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(10)`
  - 断言：`8m` 不 firing；`10m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
  - 设计理由：cancelled 大量、failed=0，同时 grounded_done 使非取消分母 increase>=20（避免被样本下限假拦截）
- [ ] **G2b-high-ratio-sample19**（作用于规则 `WoodpeckerQABusinessFailure`）
  - 输入 `input_series`：
    - `woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=R(0.475)`
    - `woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(0.475)`
  - 断言：`8m` 不 firing；`10m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G2c-cancelled-must-not-dilute**（作用于规则 `WoodpeckerQABusinessFailure`）
  - 输入 `input_series`：
    - `woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=R(5)`
    - `woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(5)`
    - `woodpecker_qa_terminal_total{outcome="cancelled", code="CLIENT_CANCEL"}=R(500)`
  - 断言：`5m30s` 不 firing；`6m` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。

### 专项组 G3：`WoodpeckerLLMStageFailureRatio` 按 `stage` 分组隔离（§4.7 专项第 3 条）

- 规格原文要求：`llm_chat` 错误率 50% 与 `llm_embed` 错误率 0% 同时存在时，只产生 `stage="llm_chat"` 标签的那一条 firing（验证 `by (stage)` 与 `on(stage)` 分组匹配没有把两个模型阶段混在一起算平均）。
- QA 实现说明：利用 promtool `exp_alerts` 对告警集合的全量精确比较——在预期列表中只放 **1 项** 且 `exp_labels` 写全 `stage="llm_chat"` 与 `severity="warning"`，既断言 `llm_chat` firing，又同时断言 `llm_embed` 没有额外 firing（若多出 `llm_embed` 告警，`got` 为 2 条与 `exp` 1 条不符直接失败）。G3 构造的 `chat` 错误样本与 `embed` 健康样本使两阶段混合平均错误率仅 10%（<20%），若 Ops 删掉 `by(stage)`/`on(stage)` 混算，告警将完全不触发（测试必失败）。另配 G3b/G3c 验证 `llm_embed` 分支单独健康不触发、单独高错带 `stage="llm_embed"` 触发，G3d 验证 `timeout` 也计入分子。

- [ ] **G3a-only-chat-fires-exact-set-1-alert**（作用于规则 `WoodpeckerLLMStageFailureRatio`）
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}=R(2)`
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(2)`
    - `woodpecker_stage_calls_total{stage="llm_embed", outcome="error"}=C(0)`
    - `woodpecker_stage_calls_total{stage="llm_embed", outcome="success"}=R(16)`
  - 断言：`12m` 不 firing；`12m30s` firing（severity=warning, stage=llm_chat）；`13m30s` firing（severity=warning, stage=llm_chat）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G3b-embed-healthy-alone-not-fires**（作用于规则 `WoodpeckerLLMStageFailureRatio`）
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_embed", outcome="error"}=C(0)`
    - `woodpecker_stage_calls_total{stage="llm_embed", outcome="success"}=R(20)`
  - 断言：`12m` 不 firing；`15m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G3c-embed-error-fires-with-embed-stage**（作用于规则 `WoodpeckerLLMStageFailureRatio`）
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_embed", outcome="error"}=R(2)`
    - `woodpecker_stage_calls_total{stage="llm_embed", outcome="success"}=R(2)`
  - 断言：`12m30s` firing（severity=warning, stage=llm_embed）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G3d-timeout-only-counts-as-failure**（作用于规则 `WoodpeckerLLMStageFailureRatio`）
  - 输入 `input_series`：
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="timeout"}=R(1)`
    - `woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(1)`
  - 断言：`15m` firing（severity=warning, stage=llm_chat）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。

### 专项组 G4：`WoodpeckerIngestFailureBurst` 窗口 gauge 与 `WoodpeckerIngestQueueBacklog` 双条件（§4.7 专项第 4 条）

- 规格原文要求：窗口 `failed` gauge 直接给数值触发（证明测试不使用 `rate()` 套 gauge）；`failed=4, success=2`（66.7%）触发，`failed=2, success=20` 不触发。
- QA 加严复核点：G4a 给**平坦常量 gauge**（4 和 2 全程不变）满 `for` 触发——若 Ops 错用 `rate()`，平坦 gauge 的速率为 0，G4a 必失败；G4b `failed=2, success=20` 同时不满足比例与数量门，另加 G4b2（`failed=4, success=20`：满足 `>=3` 但比例 16.7% <50%，不触发）与 G4b3（`failed=2, success=0`：比例 100% 但 `failed<3`，不触发）把比例门与数量门拆开独立验证；对 `IngestQueueBacklog` 用 G4c/G4d 验证 `pending>50` 和 `age>600` 两个 `or` 分支各自独立即可触发（与主表 B1 的 `pending=50, age=600` 双阈值等值不触发配合）。

- [ ] **G4a-failed4-success2-flat-gauge-fires**（作用于规则 `WoodpeckerIngestFailureBurst`）
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(4)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(2)`
  - 断言：`5m` firing（severity=warning）；`6m` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G4b-failed2-success20-not-fires**（作用于规则 `WoodpeckerIngestFailureBurst`）
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(2)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(20)`
  - 断言：`5m` 不 firing；`7m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G4b2-failed4-success20-low-ratio-not-fires**（作用于规则 `WoodpeckerIngestFailureBurst`）
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(4)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(20)`
  - 断言：`5m` 不 firing；`7m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G4b3-failed2-success0-low-count-not-fires**（作用于规则 `WoodpeckerIngestFailureBurst`）
  - 输入 `input_series`：
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}=C(2)`
    - `woodpecker_ingest_finished_tasks_window{window="15m", result="success"}=C(0)`
  - 断言：`5m` 不 firing；`7m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G4c-backlog-pending-branch-alone-fires**（作用于规则 `WoodpeckerIngestQueueBacklog`）
  - 输入 `input_series`：
    - `woodpecker_asynq_queue_tasks{state="pending"}=C(51)`
    - `woodpecker_ingest_backlog_age_seconds=C(0)`
  - 断言：`9m30s` 不 firing；`10m` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **G4d-backlog-age-branch-alone-fires**（作用于规则 `WoodpeckerIngestQueueBacklog`）
  - 输入 `input_series`：
    - `woodpecker_asynq_queue_tasks{state="pending"}=C(0)`
    - `woodpecker_ingest_backlog_age_seconds=C(601)`
  - 断言：`9m30s` 不 firing；`10m` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。

### 专项组 G5：`WoodpeckerQueueMetricsStale` 与 `WoodpeckerIngestMetricsStale` 初始 0 与新鲜时间戳（§4.7 专项第 5 条）

- 规格原文要求：时间戳为 0 持续超过 `for` 时 firing（覆盖「启动后从未采集成功」），时间戳为 `now()` 时不 firing。
- promtool 写法要点：promtool 中 `time()` 返回测试相对秒数（在 `interval=evaluation_interval=30s` 下等于 tick 秒数），因此：① `ts=0` 常量序列下，`time() - 0 > 阈值` 要等测试时间超过阈值秒数才成立，再经过 `for` 才 firing——所以 `< for` 与 firing 的 `eval_time` 必须按实际首次 firing 时刻（下表已实测）断言，不能从 `t=0` 硬算；② 「时间戳为 `now()`」用 `T(0)`（值 = `30*i`，与 `time()` 同步增长）表达当前最新时间戳，保证 `time() - ts == 0`；精确等阈值 `time()-ts == 60`（或 90）不触发已在各规则主表 B1（`T(-60)` / `T(-90)`）覆盖。

- [ ] **WoodpeckerQueueMetricsStale-ts0-fires**（作用于规则 `WoodpeckerQueueMetricsStale`）
  - 输入 `input_series`：
    - `woodpecker_queue_metrics_last_success_timestamp_seconds=C(0)`
  - 断言：`2m` 不 firing；`2m30s` firing（severity=warning）；`3m` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **WoodpeckerQueueMetricsStale-ts-now-ramp-not-fires**（作用于规则 `WoodpeckerQueueMetricsStale`）
  - 输入 `input_series`：
    - `woodpecker_queue_metrics_last_success_timestamp_seconds=R(30)`
  - 断言：`2m30s` 不 firing；`5m` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **WoodpeckerIngestMetricsStale-ts0-fires**（作用于规则 `WoodpeckerIngestMetricsStale`）
  - 输入 `input_series`：
    - `woodpecker_ingest_metrics_last_success_timestamp_seconds=C(0)`
  - 断言：`3m30s` 不 firing；`4m` firing（severity=warning）；`4m30s` firing（severity=warning）（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。
- [ ] **WoodpeckerIngestMetricsStale-ts-now-ramp-not-fires**（作用于规则 `WoodpeckerIngestMetricsStale`）
  - 输入 `input_series`：
    - `woodpecker_ingest_metrics_last_success_timestamp_seconds=R(30)`
  - 断言：`4m` 不 firing；`6m30s` 不 firing（firing 时 `severity` 须与 §4.6 一致且 `annotations` 非空精确匹配）。

---

## 5. 附加保护断言（6 项，防标签正则与最小样本门被误改；建议纳入必过项）

以下 6 块不属于规格 AC-09 五条专项文字的最低字面枚举，但变异测试与公式分析表明它们能补齐容易漏测的标签正则与精确样本边界（均已实跑通过并杀死对应变异）。本清单建议 Ops 一并覆盖；若 Ops 未包含在自写文件中，QA 可用附录 B 交叉测试集直接补验。

- [ ] **X1-zerospike-error-not-denominator-and-rerank-zero-numerator**（作用于规则 `WoodpeckerRetrievalZeroHitSpike`）
  - 序列：`woodpecker_retrieval_requests_total{result="zero_after_rerank_filter", source="chat"}=R(2)`
  - 序列：`woodpecker_retrieval_requests_total{result="error", source="chat"}=R(200)`
  - 序列：`woodpecker_retrieval_requests_total{result="nonzero", source="chat"}=R(1)`
  - 断言：`18m30s` firing（severity=warning）（firing 时 `annotations` 非空精确匹配）。
- [ ] **X2-http5xx-increase9-below-min10-not-fires**（作用于规则 `WoodpeckerHTTP5xx`）
  - 序列：`woodpecker_http_requests_total{status="500"}=R(0.5)`
  - 序列：`woodpecker_http_requests_total{status="200"}=R(0.4375)`
  - 断言：`10m` 不 firing；`11m` 不 firing（firing 时 `annotations` 非空精确匹配）。
  - 设计理由：精确最小请求量样本边界：每 30s 500 增 0.5、200 增 0.4375（均为二进制精确小数），increase[5m] 落在 [9,10) 区间（实测）且 5xx 比例高 >2%；在 10m、11m（远超 for:5m）仍因样本 <10 而不 firing，可杀死把下限 >=10 降为 >=9 的变异
- [ ] **X3-http5xx-increase10-at-min-with-10pct-fires**（作用于规则 `WoodpeckerHTTP5xx`）
  - 序列：`woodpecker_http_requests_total{status="500"}=R(0.5)`
  - 序列：`woodpecker_http_requests_total{status="200"}=R(0.5)`
  - 断言：`10m` firing（severity=critical）（firing 时 `annotations` 非空精确匹配）。
  - 设计理由：increase[5m] 精确=10（500 与 200 每 30s 各递增精确二进制小数 0.5，总步长精确 1.0）且 5xx 比例 50%>2% -> firing
- [ ] **X4-qafailure-increase20-at-min-fires**（作用于规则 `WoodpeckerQABusinessFailure`）
  - 序列：`woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}=R(0.5)`
  - 序列：`woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}=R(0.5)`
  - 断言：`14m30s` 不 firing；`15m` firing（severity=warning）（firing 时 `annotations` 非空精确匹配）。
  - 设计理由：非取消样本 increase[10m] 精确=20（step_total=1.0）且 failed 比例=50% -> firing
- [ ] **X5-llm-increase19-ratio50pct-not-fires**（作用于规则 `WoodpeckerLLMStageFailureRatio`）
  - 序列：`woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}=R(0.475)`
  - 序列：`woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(0.475)`
  - 断言：`15m` 不 firing；`16m` 不 firing（firing 时 `annotations` 非空精确匹配）。
  - 设计理由：increase[10m] 精确=19（step_total=0.95）且错误率50%>20% -> 样本下限拦截不 firing
- [ ] **X6-llm-increase20-ratio50pct-fires**（作用于规则 `WoodpeckerLLMStageFailureRatio`）
  - 序列：`woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}=R(0.5)`
  - 序列：`woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}=R(0.5)`
  - 断言：`19m30s` 不 firing；`20m` firing（severity=warning, stage=llm_chat）（firing 时 `annotations` 非空精确匹配）。
  - 设计理由：increase[10m] 精确=20（step_total=1.0）且错误率50% -> firing

---

## 6. 参考断言集的变异注入验证结果（证明能抓住错改）

QA 对 §4.6 基准 `alerts.yml` 的**副本**（在 `/tmp` 临时目录，不碰仓库文件）逐一注入以下 57 个独立变异并运行完整的 60 块参考测试集（外加 `promtool check rules` 语法检查）：

| 变异类别 | 注入数 | 被杀死数（测试变红） | 存活数 |
|---|---:|---:|---:|
| `severity` 标签篡改（11 条全覆盖） | 11 | 11 | 0 |
| `for` 持续时间缩短（11 条全覆盖） | 11 | 11 | 0 |
| 阈值比较边界收紧/放宽或比较符改写（`>`→`>=` 等） | 18 | 18 | 0 |
| 表达式结构/标签匹配/门限/注解缺陷 | 17 | 17 | 0 |
| **合计** | **57** | **57** | **0** |

变异结果：在基准文件上 60 个测试块 **全部通过**（`suite_pass_on_ref = true`）；57 个注入变异 **全部导致 `promtool check rules` 或 `promtool test rules` 非零退出**（被对应断言杀死，杀死率 100%）。

<details><summary>展开查看 57 个变异逐项清单与捕获结果</summary>

| # | 注入变异 | 捕获方式 / 首个报错规则断言 |
|---:|---|---|
| 1 | WoodpeckerAPITargetDown severity critical->warning | alertname: WoodpeckerAPITargetDown, time: 1m, |
| 2 | WoodpeckerAPITargetDown for 1m->0m30s | alertname: WoodpeckerAPITargetDown, time: 30s, |
| 3 | WoodpeckerQueueMetricsStale severity warning->critical | alertname: WoodpeckerQueueMetricsStale, time: 1m, |
| 4 | WoodpeckerQueueMetricsStale for 1m->0m30s | alertname: WoodpeckerQueueMetricsStale, time: 30s, |
| 5 | WoodpeckerIngestMetricsStale severity warning->critical | alertname: WoodpeckerIngestMetricsStale, time: 2m, |
| 6 | WoodpeckerIngestMetricsStale for 2m->1m | alertname: WoodpeckerIngestMetricsStale, time: 1m, |
| 7 | WoodpeckerIngestQueueBacklog severity warning->critical | alertname: WoodpeckerIngestQueueBacklog, time: 10m, |
| 8 | WoodpeckerIngestQueueBacklog for 10m->5m | alertname: WoodpeckerIngestQueueBacklog, time: 9m, |
| 9 | WoodpeckerIngestFailureBurst severity warning->critical | alertname: WoodpeckerIngestFailureBurst, time: 5m, |
| 10 | WoodpeckerIngestFailureBurst for 5m->2m30s | alertname: WoodpeckerIngestFailureBurst, time: 4m, |
| 11 | WoodpeckerIngestTasksStuck severity warning->critical | alertname: WoodpeckerIngestTasksStuck, time: 10m, |
| 12 | WoodpeckerIngestTasksStuck for 10m->5m | alertname: WoodpeckerIngestTasksStuck, time: 9m, |
| 13 | WoodpeckerLLMStageFailureRatio severity warning->critical | alertname: WoodpeckerLLMStageFailureRatio, time: 15m, |
| 14 | WoodpeckerLLMStageFailureRatio for 10m->5m | alertname: WoodpeckerLLMStageFailureRatio, time: 14m, |
| 15 | WoodpeckerRerankDegraded severity warning->critical | alertname: WoodpeckerRerankDegraded, time: 11m, |
| 16 | WoodpeckerRerankDegraded for 10m->5m | alertname: WoodpeckerRerankDegraded, time: 10m, |
| 17 | WoodpeckerQABusinessFailure severity warning->critical | alertname: WoodpeckerQABusinessFailure, time: 7m, |
| 18 | WoodpeckerQABusinessFailure for 5m->2m30s | alertname: WoodpeckerQABusinessFailure, time: 6m, |
| 19 | WoodpeckerRetrievalZeroHitSpike severity warning->critical | alertname: WoodpeckerRetrievalZeroHitSpike, time: 22m, |
| 20 | WoodpeckerRetrievalZeroHitSpike for 15m->7m30s | alertname: WoodpeckerRetrievalZeroHitSpike, time: 21m, |
| 21 | WoodpeckerHTTP5xx severity critical->warning | alertname: WoodpeckerHTTP5xx, time: 5m30s, |
| 22 | WoodpeckerHTTP5xx for 5m->2m30s | alertname: WoodpeckerHTTP5xx, time: 4m30s, |
| 23 | Rerank ratio >0.2 -> >=0.2 | alertname: WoodpeckerRerankDegraded, time: 30m, |
| 24 | QA ratio >0.2 -> >=0.2 | alertname: WoodpeckerQABusinessFailure, time: 30m, |
| 25 | LLM ratio >0.2 -> >=0.2 | alertname: WoodpeckerLLMStageFailureRatio, time: 30m, |
| 26 | ZeroHit ratio >0.5 -> >=0.5 | alertname: WoodpeckerRetrievalZeroHitSpike, time: 30m, |
| 27 | IngestBurst ratio >0.5 -> >=0.5 | alertname: WoodpeckerIngestFailureBurst, time: 30m, |
| 28 | HTTP5xx ratio >0.02 -> >=0.02 | alertname: WoodpeckerHTTP5xx, time: 30m, |
| 29 | QueueStale >60 -> >=60 | alertname: WoodpeckerQueueMetricsStale, time: 30m, |
| 30 | IngestStale >90 -> >=90 | alertname: WoodpeckerIngestMetricsStale, time: 30m, |
| 31 | APITargetDown ==0 -> ==1 | alertname: WoodpeckerAPITargetDown, time: 30m, |
| 32 | Backlog >50 -> >49 | alertname: WoodpeckerIngestQueueBacklog, time: 30m, |
| 33 | Backlog >600 -> >=600 | alertname: WoodpeckerIngestQueueBacklog, time: 30m, |
| 34 | Backlog or -> and | alertname: WoodpeckerIngestQueueBacklog, time: 10m, |
| 35 | TasksStuck >0 -> >1 | alertname: WoodpeckerIngestTasksStuck, time: 10m, |
| 36 | IngestBurst drop failed>=3 | alertname: WoodpeckerIngestFailureBurst, time: 5m, |
| 37 | IngestBurst wrap gauge in rate() | alertname: WoodpeckerIngestFailureBurst, time: 5m, |
| 38 | Rerank unconfigured in denominator | alertname: WoodpeckerRerankDegraded, time: 11m, |
| 39 | Rerank unconfigured in numerator | alertname: WoodpeckerRerankDegraded, time: 15m, |
| 40 | QA cancelled in denominator | alertname: WoodpeckerQABusinessFailure, time: 6m, |
| 41 | QA cancelled in numerator | alertname: WoodpeckerQABusinessFailure, time: 8m, |
| 42 | LLM drop timeout from numerator | alertname: WoodpeckerLLMStageFailureRatio, time: 15m, |
| 43 | LLM drop by(stage) and on(stage) (pooling) | alertname: WoodpeckerLLMStageFailureRatio, time: 15m, |
| 44 | ZeroHit error in denominator | alertname: WoodpeckerRetrievalZeroHitSpike, time: 18m30s, |
| 45 | ZeroHit drop zero_after_rerank_filter | alertname: WoodpeckerRetrievalZeroHitSpike, time: 18m30s, |
| 46 | HTTP5xx drop min increase>=10 | alertname: WoodpeckerHTTP5xx, time: 7m, |
| 47 | Rerank drop min sample>=10 | alertname: WoodpeckerRerankDegraded, time: 10m30s, |
| 48 | LLM drop min increase>=20 | alertname: WoodpeckerLLMStageFailureRatio, time: 14m, |
| 49 | QA drop min increase>=20 | alertname: WoodpeckerQABusinessFailure, time: 6m, |
| 50 | ZeroHit drop min increase>=20 | alertname: WoodpeckerRetrievalZeroHitSpike, time: 21m, |
| 51 | LLM min increase 20->19 | alertname: WoodpeckerLLMStageFailureRatio, time: 19m30s, |
| 52 | QA min increase 20->19 | alertname: WoodpeckerQABusinessFailure, time: 14m30s, |
| 53 | HTTP5xx min increase 10->9 | alertname: WoodpeckerHTTP5xx, time: 10m, |
| 54 | Rerank min sample 10->9 | alertname: WoodpeckerRerankDegraded, time: 14m30s, |
| 55 | IngestBurst empty summary | alertname: WoodpeckerIngestFailureBurst, time: 5m, |
| 56 | IngestBurst empty description | alertname: WoodpeckerIngestFailureBurst, time: 5m, |
| 57 | APITargetDown wrong job matcher | alertname: WoodpeckerAPITargetDown, time: 1m, |

</details>

---

## 7. 对 Ops 文件的两种独立复核执行方式（均不修改 Ops 提交的文件）

### 方式 A：按正文清单逐项审查 Ops 自写的 `alerts_test.yml` 并运行

按 §1～§5 的 `- [ ]` 逐项核对后，在仓库根目录用与监控 compose 相同镜像执行 §1 `G0-03` 的三条 `docker run` 命令。保存完整命令、stdout/stderr（含 `SUCCESS: 11 rules found`、无 `no file match pattern`）与退出码到验收证据。

### 方式 B（强烈推荐，交叉测试防「运动员兼裁判」）：用 QA 独立测试集直接测试 Ops 的 `alerts.yml`

即使 Ops 自写的 `alerts_test.yml` 全绿，也只能证明 Ops 的测试与 Ops 的规则自洽。更强的独立复核是把附录 B 的 **QA 独立参考测试集**复制到**临时目录**（绝不写入或覆盖 `deploy/monitoring/alerts_test.yml`），与 Ops 提交的 `alerts.yml` 原样副本放在一起执行：

```bash
# 在临时目录操作，绝不修改仓库内 Ops 文件
TMP_QA=$(mktemp -d /tmp/wp-r1-obs-ac09-review-XXXXXX)
mkdir -p "$TMP_QA/mnt"
cp "$PWD/deploy/monitoring/alerts.yml" "$TMP_QA/mnt/alerts.yml"     # Ops 规则原样副本
# 将本文附录 B 的 YAML 代码块内容保存为 $TMP_QA/mnt/alerts_test.yml（rule_files 为 alerts.yml，自动加载同目录文件）
sha256sum "$TMP_QA/mnt/alerts_test.yml"
# 预期 sha256（若未做任何修改）应为：ae92b11c7303986a90f3969a90f5a6b2bcf3ee2dc969b2cde7edb8291eba914c
PROM_IMAGE="prom/prometheus:v2.55.1"  # 与监控 compose 完全一致
docker run --rm --entrypoint promtool -v "$TMP_QA/mnt:/mnt:ro" "$PROM_IMAGE" check rules /mnt/alerts.yml
docker run --rm --entrypoint promtool -v "$TMP_QA/mnt:/mnt:ro" "$PROM_IMAGE" test rules /mnt/alerts_test.yml
# 检查退出码均为 0，且输出无 no file match pattern，然后清理临时目录：
rm -rf "$TMP_QA"
```

**结果判读**：
- 若 Ops 的 `alerts.yml` 在附录 B 独立测试集下全部通过，且 Ops 自写测试也满足 §1～§5 覆盖要求、CI 检查合规 → AC-09 该项复核通过，证据归档。
- 若 Ops 调整了 §4.6 允许的试点**比例阈值初值**（仅限比例/样本阈值试点初值，且 PR 有 Pdm 确认记录），附录 B 对应的精确等阈值用例（B1 与部分 `increase` 边界值）需按新阈值等比换算后再跑，并在复核报告记录「因试点初值调整换算的用例编号与新数值」；`severity`、`for` 按 §4.7 AC-09 仍须与 §4.6 表一致。其它未通过项一律作为缺陷提给 Ops 修复后复测，QA 不通过改宽测试来迁就实现。

---

## 附录 A：零依赖静态元数据检查脚本（辅助复核，不替代真实 promtool）

下面脚本已在本沙箱通过正向测试（对 §4.6 基准规则 + 附录 B 测试集返回 0）和 5 个反向测试（`summary` 置空、`severity` 写错、混入已废弃旧规则、`exp_annotations` 写成 `{}`、块内漏 `summary` 键，均返回 1）。使用时传入两个文件路径；仅支持块式 `exp_annotations` 写法（行内 map 写法请以 promtool 实测为准）。

```python
#!/usr/bin/env python3
"""AC-09 静态元数据与测试注解非空检查（仅 Python 3 标准库）。
用法：python3 check_ac09_meta.py deploy/monitoring/alerts.yml deploy/monitoring/alerts_test.yml
退出码：0 = 静态检查通过（仍需真实运行 promtool check/test rules 与人工复核语义）；1 = 发现问题。
"""
import re
import sys

EXPECTED = {
    "WoodpeckerAPITargetDown": ("critical", "1m"),
    "WoodpeckerQueueMetricsStale": ("warning", "1m"),
    "WoodpeckerIngestMetricsStale": ("warning", "2m"),
    "WoodpeckerIngestQueueBacklog": ("warning", "10m"),
    "WoodpeckerIngestFailureBurst": ("warning", "5m"),
    "WoodpeckerIngestTasksStuck": ("warning", "10m"),
    "WoodpeckerLLMStageFailureRatio": ("warning", "10m"),
    "WoodpeckerRerankDegraded": ("warning", "10m"),
    "WoodpeckerQABusinessFailure": ("warning", "5m"),
    "WoodpeckerRetrievalZeroHitSpike": ("warning", "15m"),
    "WoodpeckerHTTP5xx": ("critical", "5m"),
}


def split_rules_yml(text: str):
    """按 `      - alert: Name` 缩进块切分告警规则（兼容 2 空格缩进的列表项 `    - alert:`）。"""
    parts = []
    matches = list(re.finditer(r"^[ \t]*- alert:\s*([^\s#]+)\s*$", text, flags=re.M))
    for idx, m in enumerate(matches):
        end = matches[idx + 1].start() if idx + 1 < len(matches) else len(text)
        parts.append((m.group(1).strip("'\""), text[m.start():end]))
    return parts


def extract_scalar(block: str, key: str) -> str | None:
    m = re.search(rf"^[ \t]*{re.escape(key)}:[ \t]*(.*)$", block, flags=re.M)
    if not m:
        return None
    v = m.group(1).strip()
    if len(v) >= 2 and v[0] == v[-1] and v[0] in "'\"":
        v = v[1:-1]
    return v.strip()


def main() -> int:
    rules_path, test_path = sys.argv[1], sys.argv[2]
    errors = []
    rtext = open(rules_path, encoding="utf-8").read()
    ttext = open(test_path, encoding="utf-8").read()

    parsed = dict(split_rules_yml(rtext))
    for name, (sev, for_d) in EXPECTED.items():
        if name not in parsed:
            errors.append(f"alerts.yml 缺少规则 {name}")
            continue
        blk = parsed[name]
        got_sev = extract_scalar(blk, "severity")
        got_for = extract_scalar(blk, "for")
        if got_sev != sev:
            errors.append(f"{name} severity={got_sev!r} 应为 {sev!r}")
        if got_for != for_d:
            errors.append(f"{name} for={got_for!r} 应为 {for_d!r}")
        for ann in ("summary", "description"):
            val = extract_scalar(blk, ann)
            # 支持 `>-` / `|` 折叠块：非空块检查下一缩进行非空
            if val in (">", ">-", "|", "|-"):
                m2 = re.search(rf"{re.escape(ann)}:[^\n]*\n([ \t]+)(\S.*)", blk)
                if not m2:
                    errors.append(f"{name} {ann} 折叠块为空")
            elif not val:
                errors.append(f"{name} {ann} 为空或缺失")

    # 旧规则替代检查：不允许已替代旧规则仍并存于生产规则文件
    for obsolete in ("WoodpeckerLLMErrors", "WoodpeckerIngestRetriesPiling"):
        if re.search(rf"- alert:\s*{obsolete}\b", rtext):
            errors.append(f"已废弃旧规则 {obsolete} 仍存在于 alerts.yml（规格要求被新规则替代）")
    extra_rules = sorted(set(parsed.keys()) - set(EXPECTED.keys()))
    if extra_rules:
        errors.append(f"alerts.yml 存在 11 条基准之外的额外规则: {extra_rules}（如保留旧 WoodpeckerHighLatency 须 Pdm 书面确认口径）")

    # 测试文件中每个 exp_annotations 不能是 `{}`，且同时含非空 summary 和 description
    ann_blocks = list(re.finditer(r"exp_annotations:[ \t]*([^\n]*)", ttext))
    empty_ann = sum(1 for m in ann_blocks if m.group(1).strip() == "{}")
    # `{}` 显式空或空值都不允许出现在 firing 断言（exp_alerts: [] 块不含 exp_annotations）
    if empty_ann:
        errors.append(f"测试文件中有 {empty_ann} 处 exp_annotations 为空/简写为 {{}}，无法约束 summary/description 非空")
    n_firing_exp = sum(
        1 for m in re.finditer(r"exp_alerts:[ \t]*\n", ttext)
        if not ttext[max(0, m.start() - 40):m.start()].strip().endswith("[]")
    )
    # 更稳妥的直接计数：数 `- exp_labels:` 次数（每个预期 firing 告警项一项）
    n_items = len(re.findall(r"^\s*-\s+exp_labels:", ttext, flags=re.M))
    if n_items != len(ann_blocks):
        errors.append(f"预期告警项（- exp_labels: {n_items} 项）与 exp_annotations（{len(ann_blocks)} 处）数量不一致")
    for m in ann_blocks:
        if m.group(1).strip() == "{}":
            continue
        tail = ttext[m.end():]
        # 截取到下一个同级/上级键或下一个 - exp_labels / - eval_time
        lines = tail.splitlines()[1:]
        chunk_lines = []
        for ln in lines:
            if re.match(r"^\s{0,12}(?:- |\w+:)", ln) and not re.match(r"^\s{14,}\w+:", ln):
                break
            chunk_lines.append(ln)
        chunk = "\n".join(chunk_lines)
        for k in ("summary", "description"):
            km = re.search(rf"^[ \t]*{k}:[ \t]*['\"]?([^'\"\n]*)['\"]?[ \t]*$", chunk, flags=re.M)
            if not km or not km.group(1).strip():
                errors.append(f"某 firing 断言的 exp_annotations 缺少非空 {k}：{chunk[:120]!r}")
                break

    # 覆盖率统计：每条规则在测试中作为 alertname 出现的测试断言块次数
    for name in EXPECTED:
        cnt = len(re.findall(rf"^\s*alertname:\s*{re.escape(name)}\s*$", ttext, flags=re.M))
        if cnt < 3:
            errors.append(f"{name} 在测试文件 alert_rule_test 中出现次数 {cnt} < 3（须核对是否满足 ≥3 测试块或断言点，且 3 类语义齐全）")

    if errors:
        for e in errors:
            print("FAIL:", e)
        return 1
    print(f"STATIC-CHECK OK：11 条规则的 for/severity/非空注解、旧规则替代、测试 exp_annotations 非空且与预期告警项一一对应（{len(ann_blocks)} 项）。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
```

---

## 附录 B：QA 独立参考 `alerts_test.yml` 完整 60 块内容（供临时目录交叉测试使用）

- 文件 `sha256`：`ae92b11c7303986a90f3969a90f5a6b2bcf3ee2dc969b2cde7edb8291eba914c`
- 完整 YAML 大小约 39 KB（采用 promtool 官方 `x399` 序列缩写，便于阅读；全部 60 块已在 `interval: 30s` 下重新实测通过并重新跑完 57/57 变异 100% 检出）。
- 顶层 `rule_files` 写为 `alerts.yml`：promtool 相对测试文件所在目录解析，因此只要与待测的 Ops `alerts.yml` 副本放在同一目录即可直接运行（宿主机直接 `promtool test rules` 或 Docker `-v` 挂载均适用）。
- **严禁**把本文件直接写入 `deploy/monitoring/alerts_test.yml` 去覆盖或替代 Ops 自写的测试提交；如需随代码库沉淀 QA 测试，应放在 `tests/` 下的 QA 独立路径并在 PR 评审中明确所有权。

<details><summary>点击展开完整 60 块 YAML（可直接复制到临时目录 alerts_test.yml）</summary>

```yaml
rule_files:
  - alerts.yml
evaluation_interval: 30s
tests:
  - interval: 30s
    input_series:
      - series: 'up{job="woodpecker"}'
        values: '1x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerAPITargetDown
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerAPITargetDown
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'up{job="woodpecker"}'
        values: '0x399'
    alert_rule_test:
      - eval_time: 0m30s
        alertname: WoodpeckerAPITargetDown
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'up{job="woodpecker"}'
        values: '0x399'
    alert_rule_test:
      - eval_time: 1m
        alertname: WoodpeckerAPITargetDown
        exp_alerts:
          - exp_labels:
              job: "woodpecker"
              severity: "critical"
            exp_annotations:
              description: "Prometheus 连续抓取 woodpecker job 失败，检查 API 进程、容器网络与 METRICS_ALLOW_CIDRS。"
              summary: "Woodpecker API 指标抓取目标不可用"
      - eval_time: 2m
        alertname: WoodpeckerAPITargetDown
        exp_alerts:
          - exp_labels:
              job: "woodpecker"
              severity: "critical"
            exp_annotations:
              description: "Prometheus 连续抓取 woodpecker job 失败，检查 API 进程、容器网络与 METRICS_ALLOW_CIDRS。"
              summary: "Woodpecker API 指标抓取目标不可用"
  - interval: 30s
    input_series:
      - series: 'woodpecker_queue_metrics_last_success_timestamp_seconds'
        values: '-60+30x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_queue_metrics_last_success_timestamp_seconds'
        values: '-120x399'
    alert_rule_test:
      - eval_time: 0m30s
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_queue_metrics_last_success_timestamp_seconds'
        values: '-120x399'
    alert_rule_test:
      - eval_time: 1m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "队列深度 gauge 超过 60 秒未刷新，检查 Redis 连通与采集器状态，勿把当前展示值当成实时积压。"
              summary: "队列指标采集超时未更新"
      - eval_time: 2m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "队列深度 gauge 超过 60 秒未刷新，检查 Redis 连通与采集器状态，勿把当前展示值当成实时积压。"
              summary: "队列指标采集超时未更新"
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_metrics_last_success_timestamp_seconds'
        values: '-90+30x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_metrics_last_success_timestamp_seconds'
        values: '-200x399'
    alert_rule_test:
      - eval_time: 1m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
      - eval_time: 1m30s
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_metrics_last_success_timestamp_seconds'
        values: '-200x399'
    alert_rule_test:
      - eval_time: 2m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "摄取窗口指标超过 90 秒未刷新，检查数据库查询超时与采集器运行状态。"
              summary: "摄取任务指标采集超时未更新"
      - eval_time: 3m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "摄取窗口指标超过 90 秒未刷新，检查数据库查询超时与采集器运行状态。"
              summary: "摄取任务指标采集超时未更新"
  - interval: 30s
    input_series:
      - series: 'woodpecker_asynq_queue_tasks{state="pending"}'
        values: '50x399'
      - series: 'woodpecker_ingest_backlog_age_seconds'
        values: '600x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_asynq_queue_tasks{state="pending"}'
        values: '60x399'
    alert_rule_test:
      - eval_time: 9m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts: []
      - eval_time: 9m30s
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_asynq_queue_tasks{state="pending"}'
        values: '60x399'
    alert_rule_test:
      - eval_time: 10m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "pending 超过 50 持续 10 分钟，或最老排队任务超过 600 秒，检查 Worker 在线数与 embedding 配额。"
              summary: "摄取队列积压或任务长时间排队"
      - eval_time: 11m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "pending 超过 50 持续 10 分钟，或最老排队任务超过 600 秒，检查 Worker 在线数与 embedding 配额。"
              summary: "摄取队列积压或任务长时间排队"
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '3x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '3x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '4x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '2x399'
    alert_rule_test:
      - eval_time: 4m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
      - eval_time: 4m30s
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '4x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '2x399'
    alert_rule_test:
      - eval_time: 5m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "近 15 分钟完成且当前失败的摄取任务不少于 3 个且占比过半，检查认证、仓库超限、出站拒绝与模型向量化错误。"
              summary: "摄取任务近期失败占比突增"
      - eval_time: 6m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "近 15 分钟完成且当前失败的摄取任务不少于 3 个且占比过半，检查认证、仓库超限、出站拒绝与模型向量化错误。"
              summary: "摄取任务近期失败占比突增"
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_stale_running_tasks'
        values: '0x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerIngestTasksStuck
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerIngestTasksStuck
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_stale_running_tasks'
        values: '1x399'
    alert_rule_test:
      - eval_time: 9m
        alertname: WoodpeckerIngestTasksStuck
        exp_alerts: []
      - eval_time: 9m30s
        alertname: WoodpeckerIngestTasksStuck
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_stale_running_tasks'
        values: '1x399'
    alert_rule_test:
      - eval_time: 10m
        alertname: WoodpeckerIngestTasksStuck
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "running 任务心跳时间已超僵尸阈值且持续 10 分钟未被清扫，检查 Worker 心跳与僵尸清扫器。"
              summary: "存在超时的运行中摄取任务未被回收"
      - eval_time: 11m
        alertname: WoodpeckerIngestTasksStuck
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "running 任务心跳时间已超僵尸阈值且持续 10 分钟未被清扫，检查 Worker 心跳与僵尸清扫器。"
              summary: "存在超时的运行中摄取任务未被回收"
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}'
        values: '0+1x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+4x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}'
        values: '0+1x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+1x399'
    alert_rule_test:
      - eval_time: 14m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
      - eval_time: 14m30s
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}'
        values: '0+1x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+1x399'
    alert_rule_test:
      - eval_time: 15m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_chat"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
      - eval_time: 16m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_chat"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0+1x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+4x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0+1.5x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+3.5x399'
    alert_rule_test:
      - eval_time: 10m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
      - eval_time: 10m30s
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0+1.5x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+3.5x399'
    alert_rule_test:
      - eval_time: 11m
        alertname: WoodpeckerRerankDegraded
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "已配置 rerank 的检索中超过 20% 降级回 RRF 序，回答引用质量可能下降；未配置 rerank 不计入本告警。"
              summary: "Rerank 失败降级比例超过 20%"
      - eval_time: 12m
        alertname: WoodpeckerRerankDegraded
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "已配置 rerank 的检索中超过 20% 降级回 RRF 序，回答引用质量可能下降；未配置 rerank 不计入本告警。"
              summary: "Rerank 失败降级比例超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0+1x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+4x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0+1.5x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+3.5x399'
    alert_rule_test:
      - eval_time: 6m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
      - eval_time: 6m30s
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0+1.5x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+3.5x399'
    alert_rule_test:
      - eval_time: 7m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "排除客户端主动取消后的问答终态中失败比例超过 20%（含 HTTP 200 SSE 内的 error 终态），结合 code 标签排查。"
              summary: "问答业务失败比例超过 20%"
      - eval_time: 8m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "排除客户端主动取消后的问答终态中失败比例超过 20%（含 HTTP 200 SSE 内的 error 终态），结合 code 标签排查。"
              summary: "问答业务失败比例超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_retrieval_requests_total{result="zero_raw_candidates", source="search_page"}'
        values: '0+5x399'
      - series: 'woodpecker_retrieval_requests_total{result="nonzero", source="search_page"}'
        values: '0+5x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_retrieval_requests_total{result="zero_raw_candidates", source="search_page"}'
        values: '0+1x399'
      - series: 'woodpecker_retrieval_requests_total{result="nonzero", source="search_page"}'
        values: '0+0.5x399'
    alert_rule_test:
      - eval_time: 9m
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts: []
      - eval_time: 21m
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts: []
      - eval_time: 21m30s
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_retrieval_requests_total{result="zero_raw_candidates", source="search_page"}'
        values: '0+1x399'
      - series: 'woodpecker_retrieval_requests_total{result="nonzero", source="search_page"}'
        values: '0+0.5x399'
    alert_rule_test:
      - eval_time: 22m
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "非错误检索中零命中超过一半并持续 15 分钟，查看检索结果分布区分原始候选为零还是被 rerank 阈值截空。"
              summary: "检索零命中率超过 50%"
      - eval_time: 23m
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "非错误检索中零命中超过一半并持续 15 分钟，查看检索结果分布区分原始候选为零还是被 rerank 阈值截空。"
              summary: "检索零命中率超过 50%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_http_requests_total{status="500"}'
        values: '0+10x399'
      - series: 'woodpecker_http_requests_total{status="200"}'
        values: '0+490x399'
    alert_rule_test:
      - eval_time: 30m
        alertname: WoodpeckerHTTP5xx
        exp_alerts: []
      - eval_time: 31m
        alertname: WoodpeckerHTTP5xx
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_http_requests_total{status="500"}'
        values: '0+0.4x399'
      - series: 'woodpecker_http_requests_total{status="200"}'
        values: '0+9.6x399'
    alert_rule_test:
      - eval_time: 4m30s
        alertname: WoodpeckerHTTP5xx
        exp_alerts: []
      - eval_time: 5m
        alertname: WoodpeckerHTTP5xx
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_http_requests_total{status="500"}'
        values: '0+0.4x399'
      - series: 'woodpecker_http_requests_total{status="200"}'
        values: '0+9.6x399'
    alert_rule_test:
      - eval_time: 5m30s
        alertname: WoodpeckerHTTP5xx
        exp_alerts:
          - exp_labels:
              severity: "critical"
            exp_annotations:
              description: "5xx 比例超过 2% 且 5 分钟内请求量不少于 10，检查 API 日志与依赖服务；SSE 内业务错误另看问答业务失败告警。"
              summary: "HTTP 5xx 比例超过 2%"
      - eval_time: 6m30s
        alertname: WoodpeckerHTTP5xx
        exp_alerts:
          - exp_labels:
              severity: "critical"
            exp_annotations:
              description: "5xx 比例超过 2% 且 5 分钟内请求量不少于 10，检查 API 日志与依赖服务；SSE 内业务错误另看问答业务失败告警。"
              summary: "HTTP 5xx 比例超过 2%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="unconfigured"}'
        values: '0+50x399'
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+1x399'
    alert_rule_test:
      - eval_time: 12m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
      - eval_time: 15m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0+0.075x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+0.175x399'
    alert_rule_test:
      - eval_time: 12m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
      - eval_time: 15m
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0+0.3x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+0.7x399'
    alert_rule_test:
      - eval_time: 14m30s
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
      - eval_time: 15m
        alertname: WoodpeckerRerankDegraded
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "已配置 rerank 的检索中超过 20% 降级回 RRF 序，回答引用质量可能下降；未配置 rerank 不计入本告警。"
              summary: "Rerank 失败降级比例超过 20%"
      - eval_time: 15m30s
        alertname: WoodpeckerRerankDegraded
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "已配置 rerank 的检索中超过 20% 降级回 RRF 序，回答引用质量可能下降；未配置 rerank 不计入本告警。"
              summary: "Rerank 失败降级比例超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="cancelled", code="CLIENT_CANCEL"}'
        values: '0+500x399'
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+10x399'
    alert_rule_test:
      - eval_time: 8m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
      - eval_time: 10m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0+0.475x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+0.475x399'
    alert_rule_test:
      - eval_time: 8m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
      - eval_time: 10m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0+5x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+5x399'
      - series: 'woodpecker_qa_terminal_total{outcome="cancelled", code="CLIENT_CANCEL"}'
        values: '0+500x399'
    alert_rule_test:
      - eval_time: 5m30s
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
      - eval_time: 6m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "排除客户端主动取消后的问答终态中失败比例超过 20%（含 HTTP 200 SSE 内的 error 终态），结合 code 标签排查。"
              summary: "问答业务失败比例超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}'
        values: '0+2x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+2x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_embed", outcome="error"}'
        values: '0x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_embed", outcome="success"}'
        values: '0+16x399'
    alert_rule_test:
      - eval_time: 12m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
      - eval_time: 12m30s
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_chat"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
      - eval_time: 13m30s
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_chat"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_embed", outcome="error"}'
        values: '0x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_embed", outcome="success"}'
        values: '0+20x399'
    alert_rule_test:
      - eval_time: 12m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
      - eval_time: 15m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_embed", outcome="error"}'
        values: '0+2x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_embed", outcome="success"}'
        values: '0+2x399'
    alert_rule_test:
      - eval_time: 12m30s
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_embed"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="timeout"}'
        values: '0+1x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+1x399'
    alert_rule_test:
      - eval_time: 15m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_chat"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '4x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '2x399'
    alert_rule_test:
      - eval_time: 5m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "近 15 分钟完成且当前失败的摄取任务不少于 3 个且占比过半，检查认证、仓库超限、出站拒绝与模型向量化错误。"
              summary: "摄取任务近期失败占比突增"
      - eval_time: 6m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "近 15 分钟完成且当前失败的摄取任务不少于 3 个且占比过半，检查认证、仓库超限、出站拒绝与模型向量化错误。"
              summary: "摄取任务近期失败占比突增"
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '2x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '20x399'
    alert_rule_test:
      - eval_time: 5m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
      - eval_time: 7m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '4x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '20x399'
    alert_rule_test:
      - eval_time: 5m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
      - eval_time: 7m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="failed"}'
        values: '2x399'
      - series: 'woodpecker_ingest_finished_tasks_window{window="15m", result="success"}'
        values: '0x399'
    alert_rule_test:
      - eval_time: 5m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
      - eval_time: 7m
        alertname: WoodpeckerIngestFailureBurst
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_asynq_queue_tasks{state="pending"}'
        values: '51x399'
      - series: 'woodpecker_ingest_backlog_age_seconds'
        values: '0x399'
    alert_rule_test:
      - eval_time: 9m30s
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts: []
      - eval_time: 10m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "pending 超过 50 持续 10 分钟，或最老排队任务超过 600 秒，检查 Worker 在线数与 embedding 配额。"
              summary: "摄取队列积压或任务长时间排队"
  - interval: 30s
    input_series:
      - series: 'woodpecker_asynq_queue_tasks{state="pending"}'
        values: '0x399'
      - series: 'woodpecker_ingest_backlog_age_seconds'
        values: '601x399'
    alert_rule_test:
      - eval_time: 9m30s
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts: []
      - eval_time: 10m
        alertname: WoodpeckerIngestQueueBacklog
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "pending 超过 50 持续 10 分钟，或最老排队任务超过 600 秒，检查 Worker 在线数与 embedding 配额。"
              summary: "摄取队列积压或任务长时间排队"
  - interval: 30s
    input_series:
      - series: 'woodpecker_queue_metrics_last_success_timestamp_seconds'
        values: '0x399'
    alert_rule_test:
      - eval_time: 2m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts: []
      - eval_time: 2m30s
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "队列深度 gauge 超过 60 秒未刷新，检查 Redis 连通与采集器状态，勿把当前展示值当成实时积压。"
              summary: "队列指标采集超时未更新"
      - eval_time: 3m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "队列深度 gauge 超过 60 秒未刷新，检查 Redis 连通与采集器状态，勿把当前展示值当成实时积压。"
              summary: "队列指标采集超时未更新"
  - interval: 30s
    input_series:
      - series: 'woodpecker_queue_metrics_last_success_timestamp_seconds'
        values: '0+30x399'
    alert_rule_test:
      - eval_time: 2m30s
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts: []
      - eval_time: 5m
        alertname: WoodpeckerQueueMetricsStale
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_metrics_last_success_timestamp_seconds'
        values: '0x399'
    alert_rule_test:
      - eval_time: 3m30s
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
      - eval_time: 4m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "摄取窗口指标超过 90 秒未刷新，检查数据库查询超时与采集器运行状态。"
              summary: "摄取任务指标采集超时未更新"
      - eval_time: 4m30s
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "摄取窗口指标超过 90 秒未刷新，检查数据库查询超时与采集器运行状态。"
              summary: "摄取任务指标采集超时未更新"
  - interval: 30s
    input_series:
      - series: 'woodpecker_ingest_metrics_last_success_timestamp_seconds'
        values: '0+30x399'
    alert_rule_test:
      - eval_time: 4m
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
      - eval_time: 6m30s
        alertname: WoodpeckerIngestMetricsStale
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_rerank_step_total{outcome="failed"}'
        values: '0+1.5x399'
      - series: 'woodpecker_rerank_step_total{outcome="applied"}'
        values: '0+3.5x399'
      - series: 'woodpecker_rerank_step_total{outcome="unconfigured"}'
        values: '0+100x399'
    alert_rule_test:
      - eval_time: 10m30s
        alertname: WoodpeckerRerankDegraded
        exp_alerts: []
      - eval_time: 11m
        alertname: WoodpeckerRerankDegraded
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "已配置 rerank 的检索中超过 20% 降级回 RRF 序，回答引用质量可能下降；未配置 rerank 不计入本告警。"
              summary: "Rerank 失败降级比例超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_retrieval_requests_total{result="zero_after_rerank_filter", source="chat"}'
        values: '0+2x399'
      - series: 'woodpecker_retrieval_requests_total{result="error", source="chat"}'
        values: '0+200x399'
      - series: 'woodpecker_retrieval_requests_total{result="nonzero", source="chat"}'
        values: '0+1x399'
    alert_rule_test:
      - eval_time: 18m30s
        alertname: WoodpeckerRetrievalZeroHitSpike
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "非错误检索中零命中超过一半并持续 15 分钟，查看检索结果分布区分原始候选为零还是被 rerank 阈值截空。"
              summary: "检索零命中率超过 50%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_http_requests_total{status="500"}'
        values: '0+0.5x399'
      - series: 'woodpecker_http_requests_total{status="200"}'
        values: '0+0.4375x399'
    alert_rule_test:
      - eval_time: 10m
        alertname: WoodpeckerHTTP5xx
        exp_alerts: []
      - eval_time: 11m
        alertname: WoodpeckerHTTP5xx
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_http_requests_total{status="500"}'
        values: '0+0.5x399'
      - series: 'woodpecker_http_requests_total{status="200"}'
        values: '0+0.5x399'
    alert_rule_test:
      - eval_time: 10m
        alertname: WoodpeckerHTTP5xx
        exp_alerts:
          - exp_labels:
              severity: "critical"
            exp_annotations:
              description: "5xx 比例超过 2% 且 5 分钟内请求量不少于 10，检查 API 日志与依赖服务；SSE 内业务错误另看问答业务失败告警。"
              summary: "HTTP 5xx 比例超过 2%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_qa_terminal_total{outcome="failed", code="LLM_001"}'
        values: '0+0.5x399'
      - series: 'woodpecker_qa_terminal_total{outcome="grounded_done", code="OK"}'
        values: '0+0.5x399'
    alert_rule_test:
      - eval_time: 14m30s
        alertname: WoodpeckerQABusinessFailure
        exp_alerts: []
      - eval_time: 15m
        alertname: WoodpeckerQABusinessFailure
        exp_alerts:
          - exp_labels:
              severity: "warning"
            exp_annotations:
              description: "排除客户端主动取消后的问答终态中失败比例超过 20%（含 HTTP 200 SSE 内的 error 终态），结合 code 标签排查。"
              summary: "问答业务失败比例超过 20%"
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}'
        values: '0+0.475x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+0.475x399'
    alert_rule_test:
      - eval_time: 15m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
      - eval_time: 16m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
  - interval: 30s
    input_series:
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="error"}'
        values: '0+0.5x399'
      - series: 'woodpecker_stage_calls_total{stage="llm_chat", outcome="success"}'
        values: '0+0.5x399'
    alert_rule_test:
      - eval_time: 19m30s
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts: []
      - eval_time: 20m
        alertname: WoodpeckerLLMStageFailureRatio
        exp_alerts:
          - exp_labels:
              severity: "warning"
              stage: "llm_chat"
            exp_annotations:
              description: "llm_chat 或 llm_embed 阶段近 10 分钟错误加超时比例超过 20% 且调用量达标，检查供应商状态、限流与密钥。"
              summary: "模型调用错误与超时占比超过 20%"
```

</details>
