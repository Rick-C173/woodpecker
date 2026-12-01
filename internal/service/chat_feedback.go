// 本文件由 chat.go 拆分（阶段四-11）：回答反馈（FR-14）主题。
package service

import (
	"context"
	"errors"
	"strings"

	"woodpecker/internal/model"
	"woodpecker/internal/repo"
)

// Feedback 点踩（FR-14）：仅回答消息；重复覆盖；reason=4（其他）comment 必填。
func (s *ChatService) Feedback(ctx context.Context, messageID, userID int64, isAdmin bool, reason int16, comment string) error {
	m, err := s.store.GetMessageByID(ctx, messageID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "消息不存在")
		}
		return err
	}
	if m.Role != model.MsgRoleAssistant {
		return NewServiceError(CodeValidation, "仅回答消息可反馈")
	}
	c, err := s.canAccess(ctx, m.ConversationID, userID, isAdmin)
	if err != nil {
		return err
	}
	if c.UserID != userID {
		return NewServiceError(CodeNotFound, "会话不存在")
	}
	if reason < model.FBReasonIrrelevant || reason > model.FBReasonOther {
		return NewServiceError(CodeValidation, "reason 取值 1-4")
	}
	comment = strings.TrimSpace(comment)
	if reason == model.FBReasonOther && comment == "" {
		return NewServiceError(CodeValidation, "原因选择“其他”时必须填写说明")
	}
	var commentPtr *string
	if comment != "" {
		commentPtr = &comment
	}
	return s.store.UpsertFeedback(ctx, &model.Feedback{
		MessageID: messageID, UserID: userID, Reason: reason, Comment: commentPtr, CreatedAt: s.now(),
	})
}

// DeleteFeedback 撤销点踩（FR-14）：无记录 → 404。
func (s *ChatService) DeleteFeedback(ctx context.Context, messageID, userID int64) error {
	if err := s.store.DeleteFeedback(ctx, messageID, userID); err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return NewServiceError(CodeNotFound, "未找到该反馈")
		}
		return err
	}
	return nil
}
