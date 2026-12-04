/**
 * TanStack Query key 工厂（架构 §1.2）：前缀分段，与后端资源树对齐。
 * 失效纪律：mutation 成功后按资源前缀 invalidate（如 qk.kbs.documents(kbId, {})）。
 */

export const qk = {
  // 认证态由 AuthProvider 派生，非 Query
  auth: {
    session: ['auth', 'session'] as const,
  },
  // 个人资料（GET /api/v1/auth/me）：昵称/邮箱改绑状态/手机号/头像标记
  profile: {
    me: ['profile', 'me'] as const,
  },
  kbs: {
    list: ['kbs'] as const,
    detail: (kbId: number) => ['kbs', kbId] as const,
    members: (kbId: number) => ['kbs', kbId, 'members'] as const,
    documents: (kbId: number, filters: Record<string, unknown>) =>
      ['kbs', kbId, 'documents', filters] as const,
    document: (kbId: number, docId: number) => ['kbs', kbId, 'documents', docId] as const,
    filePreview: (kbId: number, docId: number, fileId: number) =>
      ['kbs', kbId, 'documents', docId, 'files', fileId, 'content'] as const,
    search: (kbId: number, query: string) => ['kbs', kbId, 'search', query] as const,
    conversations: (kbId: number) => ['kbs', kbId, 'conversations'] as const,
    modelConfig: (kbId: number) => ['kbs', kbId, 'model-config'] as const,
    embeddingConfig: (kbId: number) => ['kbs', kbId, 'embedding-config'] as const,
  },
  conversations: {
    detail: (cId: number) => ['conversations', cId] as const, // 消息历史
    recent: (limit: number) => ['conversations', 'recent', limit] as const, // 跨库最近会话
  },
  tokens: {
    list: ['tokens'] as const,
  },
  chatModels: {
    catalog: ['chat-models'] as const,
    mine: ['chat-models', 'mine'] as const,
  },
  admin: {
    users: ['admin', 'users'] as const,
    models: ['admin', 'models'] as const,
    settings: ['admin', 'settings'] as const,
    audit: ['admin', 'audit'] as const,
    feedbacks: ['admin', 'feedbacks'] as const,
    feedbacksStats: ['admin', 'feedbacks', 'stats'] as const,
  },
} as const;
