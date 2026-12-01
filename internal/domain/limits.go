// Package domain 跨层共享的领域常量（阶段四工程减负-13，md/核心架构与痛点.md §7）：
// 单一事实源，消除 service/worker 两处重复定义的漂移风险（痛点 A3）。
// 仅收录「多包引用」的参数；包内私有常量仍留在各自包内。
package domain

// 摄取仓库配额（PRD §6 R2）：worker 拉取 Git 仓库/本地目录时的硬限制，
// 唯一定义于此，worker 经参数传给 rag.Fetch（rag 不反向依赖本包）。
const (
	MaxRepoBytes int64 = 1 << 30 // 仓库/目录总大小上限（1GB）
	MaxRepoFiles int   = 50000   // 仓库/目录文件数上限
)
