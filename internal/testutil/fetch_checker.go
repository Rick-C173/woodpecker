package testutil

import "context"

// AllowAllTargets 放行任意拉取目标的出站校验（测试用）。用例里的仓库与网页地址多为占位值，
// 注入后 CreateGit / CreateURL 不会触发真实的 DNS 解析，测试保持离线可跑。
// 需要验证出站策略本身的用例请直接构造 netguard.Policy。
type AllowAllTargets struct{}

// CheckHost 实现 service.FetchChecker：一律放行。
func (AllowAllTargets) CheckHost(context.Context, string) error { return nil }
