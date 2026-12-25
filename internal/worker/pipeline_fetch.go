// 本文件由 pipeline.go 拆分（阶段四-11）：内容拉取分流（R1/R1b/R2 过滤在 rag 层完成）主题。
package worker

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"woodpecker/internal/domain"
	"woodpecker/internal/model"
	"woodpecker/internal/rag"
)

// R2 限制（拉取时判定）唯一定义于 internal/domain（阶段四-13：与 service 消除重复）。
// 引用见 fetch 分流的 rag.FetchGit/FetchLocalDir 调用处（domain.MaxRepoBytes/MaxRepoFiles）。

// fetch 按文档类型拉取内容（R1/R1b/R2 过滤在 rag 层完成）。
func (p *Pipeline) fetch(ctx context.Context, d *model.Document, _ *model.IngestTask) (*rag.FetchResult, error) {
	raw := ""
	if p.settings != nil {
		raw, _ = p.settings.GetString(ctx, "exclusion_rules", "")
	}
	excl := rag.ParseExclusionRules(raw)
	ignore := []string(d.IgnoreRules)

	switch d.Type {
	case model.DocTypeGit:
		cred := rag.Credential{}
		if len(d.CredentialEnc) > 0 {
			plain, derr := p.cipher.Decrypt(d.CredentialEnc)
			if derr != nil {
				return nil, fmt.Errorf("解密仓库凭证: %w", derr)
			}
			// 新数据为 {"kind","secret"}；旧数据为裸 token 字符串 → 按 token 兼容（审计 P1-12）
			cred = rag.ParseCredential(plain)
		}
		ref := ""
		if d.GitRef != nil {
			ref = *d.GitRef
		}
		if d.RepoURL == nil {
			return nil, errors.New("缺少仓库地址")
		}
		return rag.FetchGit(ctx, *d.RepoURL, ref, cred, domain.MaxRepoBytes, domain.MaxRepoFiles, ignore, excl, p.fetchPolicy)

	case model.DocTypeUpload:
		// blobs 注入（阶段三-8）：经 Store 保证内容本地可用（S3 先拉到临时目录），
		// 内容已在内存中读入 FetchResult 后即可清理；未注入时保持直读 uploadDir 的旧行为。
		if p.blobs != nil {
			local, cleanup, berr := p.blobs.EnsureLocal(ctx, d.KBID, d.ID)
			if berr != nil {
				return nil, fmt.Errorf("拉取上传文件: %w", berr)
			}
			defer cleanup()
			return rag.FetchLocalDir(ctx, local, domain.MaxRepoBytes, domain.MaxRepoFiles, ignore, excl)
		}
		return rag.FetchLocalDir(ctx, p.uploadPath(d), domain.MaxRepoBytes, domain.MaxRepoFiles, ignore, excl)

	case model.DocTypeURL:
		if d.SourceURL == nil {
			return nil, errors.New("缺少源 URL")
		}
		body, title, err := rag.FetchURL(ctx, *d.SourceURL, p.fetchPolicy)
		if err != nil {
			return nil, err
		}
		name := title
		if name == "" {
			name = rag.URLDisplayName(*d.SourceURL)
		} else {
			name = strings.Join(strings.Fields(name), " ")
		}
		// document_files.path 上限 VARCHAR(1000)：网页 <title> 或回退 URL 都可能超长，
		// 统一截断并附哈希后缀避免超长写库失败（PG 22001）及不同长标题相互覆盖。
		name = rag.TruncateWithHash(name, 200)
		res := &rag.FetchResult{}
		if rag.IsExcluded(name, ignore, excl) {
			res.Excluded = append(res.Excluded, name)
		} else {
			res.Files = []rag.SourceFile{{Path: name, Content: body}}
			res.TotalSize = int64(len(body))
			res.FileSeen = 1
		}
		return res, nil
	}
	return nil, fmt.Errorf("未知文档类型 %d", d.Type)
}

// uploadPath 上传文档的落地目录（与 service.CreateUpload 一致）。
func (p *Pipeline) uploadPath(d *model.Document) string {
	return fmt.Sprintf("%s/%d/%d", p.uploadDir, d.KBID, d.ID)
}
