// Package wiring API 与 worker 两个进程共用的服务装配。
//
// 同一个服务在两个进程里各写一份装配的代价已经付过一次：worker 的 ModelConfigService 漏接
// 知识库级覆盖，启用了库级向量模型的知识库被全局默认模型向量化，而检索按覆盖模型过滤分块，
// 向量召回归零。凡"两个进程都要用、且带必须调用的 SetXxx"的装配收敛到这里，cmd 层只调用。
package wiring

import (
	"fmt"

	"gorm.io/gorm"

	"woodpecker/internal/blobstore"
	"woodpecker/internal/cache"
	"woodpecker/internal/config"
	"woodpecker/internal/llm"
	"woodpecker/internal/repo"
	"woodpecker/internal/service"
)

// ModelConfigService 装配模型配置服务：全局默认配置 + 知识库级覆盖（重排 / 向量）+ 分块归属统计。
// API 与 worker 必须用同一个函数：摄取（worker）与检索（API）要解析出同一个向量模型。
func ModelConfigService(db *gorm.DB, cipher service.ModelCipher, kv cache.KVCache,
	tester llm.Tester, audit *service.AuditService) *service.ModelConfigService {
	svc := service.NewModelConfigService(repo.NewModelCfgRepo(db), cipher, kv, tester, audit)
	svc.SetKBModelConfigRepo(repo.NewKBRepo(db))
	svc.SetChunkEmbeddingStats(repo.NewSearchRepo(db))
	return svc
}

// DocumentService 装配文档服务：上传暂存存储 + 网页 / Git 拉取的出站策略（防 SSRF）。
func DocumentService(db *gorm.DB, cfg *config.Config, cipher service.ModelCipher,
	queue service.Enqueuer, audit *service.AuditService) (*service.DocumentService, error) {
	svc := service.NewDocumentService(repo.NewDocumentRepo(db), repo.NewSettingRepo(db), cipher, queue, audit)
	blobs, err := blobstore.FromConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("初始化上传暂存存储: %w", err)
	}
	svc.SetBlobStore(blobs)
	svc.SetFetchPolicy(cfg.FetchPolicy())
	// 与 API 使用同一个 feature_flags 事实源，避免关闭 auto_sync 后 worker 仍周期入队。
	flags := service.NewFeatureFlagService(repo.NewFeatureFlagRepo(db), audit)
	svc.SetAutoSyncGate(flags.Enabled)
	return svc, nil
}
