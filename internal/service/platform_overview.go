package service

import (
	"context"
	"errors"

	"woodpecker/internal/mail"
	"woodpecker/internal/repo"
)

// PlatformChecklist 平台新手引导/配置检查。
type PlatformChecklist struct {
	HasKB                  bool `json:"has_kb"`
	HasDocument            bool `json:"has_document"`
	HasMember              bool `json:"has_member"`
	HasConversation        bool `json:"has_conversation"`
	SMTPConfigured         bool `json:"smtp_configured"`
	ModelServiceConfigured bool `json:"model_service_configured"`
}

// PlatformOverview 平台首页（P1）：业务计数 + 引导清单 + 最近反馈。
type PlatformOverview struct {
	UsersTotal          int64                   `json:"users_total"`
	UsersActive         int64                   `json:"users_active"`
	KBsTotal            int64                   `json:"kbs_total"`
	DocumentsTotal      int64                   `json:"documents_total"`
	DocumentsReady      int64                   `json:"documents_ready"`
	DocumentsFailed     int64                   `json:"documents_failed"`
	DocumentsProcessing int64                   `json:"documents_processing"`
	ConversationsTotal  int64                   `json:"conversations_total"`
	FeedbacksTotal      int64                   `json:"feedbacks_total"`
	ModelServices       int64                   `json:"model_services_enabled"`
	Checklist           PlatformChecklist       `json:"checklist"`
	RecentFeedbacks     []repo.FeedbackAdminRow `json:"recent_feedbacks"`
}

// OverviewStatsStore 平台计数仓储（repo.OverviewRepo 满足）。
type OverviewStatsStore interface {
	PlatformStats(ctx context.Context) (*repo.PlatformStats, error)
}

// SMTPConfigLoader SMTP 配置读取（*mail.SMTPSettingStore 满足）。
type SMTPConfigLoader interface {
	Load(ctx context.Context) (*mail.Config, error)
}

// PlatformOverviewService 平台首页聚合（P1）。
type PlatformOverviewService struct {
	stats    OverviewStatsStore
	feedback FeedbackLookup
	smtp     SMTPConfigLoader
}

func NewPlatformOverviewService(stats OverviewStatsStore, feedback FeedbackLookup, smtp SMTPConfigLoader) *PlatformOverviewService {
	return &PlatformOverviewService{stats: stats, feedback: feedback, smtp: smtp}
}

// Get 平台首页数据：计数 + 清单 + 最近 5 条反馈（含摘要，仅平台管理员可见）。
func (s *PlatformOverviewService) Get(ctx context.Context) (*PlatformOverview, error) {
	stats, err := s.stats.PlatformStats(ctx)
	if err != nil {
		return nil, err
	}
	out := &PlatformOverview{
		UsersTotal:          stats.UsersTotal,
		UsersActive:         stats.UsersActive,
		KBsTotal:            stats.KBsTotal,
		DocumentsTotal:      stats.DocumentsTotal,
		DocumentsReady:      stats.DocumentsReady,
		DocumentsFailed:     stats.DocumentsFailed,
		DocumentsProcessing: stats.DocumentsProcessing,
		ConversationsTotal:  stats.ConversationsTotal,
		FeedbacksTotal:      stats.FeedbacksTotal,
		ModelServices:       stats.ModelServices,
		RecentFeedbacks:     []repo.FeedbackAdminRow{},
	}
	out.Checklist = PlatformChecklist{
		HasKB:                  stats.KBsTotal > 0,
		HasDocument:            stats.DocumentsTotal > 0,
		HasMember:              stats.UsersTotal > 1,
		HasConversation:        stats.ConversationsTotal > 0,
		ModelServiceConfigured: stats.ModelServices > 0,
	}
	if s.smtp != nil {
		if _, err := s.smtp.Load(ctx); err == nil {
			out.Checklist.SMTPConfigured = true
		} else if !errors.Is(err, mail.ErrNotConfigured) {
			return nil, err
		}
	}
	rows, _, err := s.feedback.ListFeedbacks(ctx, repo.FeedbackQuery{Page: 1, PerPage: 5})
	if err != nil {
		return nil, err
	}
	if rows != nil {
		out.RecentFeedbacks = rows
	}
	return out, nil
}
