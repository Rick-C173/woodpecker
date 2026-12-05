package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"woodpecker/internal/httpx"
	"woodpecker/internal/middleware"
	"woodpecker/internal/model"
	"woodpecker/internal/service"
)

// ModelCfgHandler 模型服务配置端点（FR-12，管理员）。
type ModelCfgHandler struct {
	svc *service.ModelConfigService
}

func NewModelCfgHandler(svc *service.ModelConfigService) *ModelCfgHandler {
	return &ModelCfgHandler{svc: svc}
}

// ListServices GET /api/v1/admin/platform/model-services：API Key 不回显，仅 has_key。
//
//	@Summary	模型服务列表（管理员）
//	@Description	模型服务列表。**API Key 永不回显**，仅返回 has_key 标记；entry_count 为服务下条目数。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Success	200	{object}	object{items=[]service.ModelServiceItem}
//	@Failure	403	{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-services [get]
//	@Security	BearerAuth
func (h *ModelCfgHandler) ListServices(c *gin.Context) {
	items, err := h.svc.ListServices(c.Request.Context())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

type createModelServiceReq struct {
	Name    string `json:"name" binding:"required"`
	BaseURL string `json:"base_url" binding:"required"`
	APIKey  string `json:"api_key" binding:"required"`
}

// CreateService POST /api/v1/admin/platform/model-services。
//
//	@Summary	新建模型服务（管理员）
//	@Description	新建模型服务。base_url 为 OpenAI 兼容端点前缀；api_key 以 AES-GCM 加密落库、永不回显。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		body	body		object{name=string,base_url=string,api_key=string}	true	"服务名称、端点与密钥"
//	@Success	201		{object}	service.ModelServiceItem
//	@Failure	422		{object}	object{code=string,message=string,request_id=string}
//	@Failure	403	{object}	httpx.ErrorBody	"FORBIDDEN：非管理员"
//	@Router		/api/v1/admin/platform/model-services [post]
//	@Security	BearerAuth
func (h *ModelCfgHandler) CreateService(c *gin.Context) {
	var req createModelServiceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "name、base_url 与 api_key 不能为空")
		return
	}
	item, err := h.svc.CreateService(c.Request.Context(), middleware.UserID(c), req.Name, req.BaseURL, req.APIKey, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.Created(c, item)
}

type patchModelServiceReq struct {
	Name    *string `json:"name"`
	BaseURL *string `json:"base_url"`
	APIKey  *string `json:"api_key"` // 缺省=不修改
	Enabled *bool   `json:"enabled"`
}

// UpdateService PATCH /api/v1/admin/platform/model-services/{id}。
//
//	@Summary	修改模型服务（管理员）
//	@Description	修改模型服务，字段缺省不修改；api_key 缺省=不修改。
//	@Description
//	@Description	保护规则：停用（enabled=false）仍持有默认条目的服务 → 422 MODEL_004（须先把该用途默认条目切到其他服务）。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int															true	"服务 ID"
//	@Param		body	body		object{name=string,base_url=string,api_key=string,enabled=bool}	true	"待修改字段（均可缺省）"
//	@Success	200		{object}	service.ModelServiceItem
//	@Failure	404		{object}	object{code=string,message=string,request_id=string}
//	@Failure	422		{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-services/{id} [patch]
//	@Security	BearerAuth
func (h *ModelCfgHandler) UpdateService(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型服务不存在")
		return
	}
	var req patchModelServiceReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请求体非法")
		return
	}
	item, err := h.svc.UpdateService(c.Request.Context(), middleware.UserID(c), id, req.Name, req.BaseURL, req.APIKey, req.Enabled, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// DeleteService DELETE /api/v1/admin/platform/model-services/{id}：存在条目 → 409 MODEL_003。
//
//	@Summary	删除模型服务（管理员）
//	@Description	删除模型服务。
//	@Description
//	@Description	保护规则：服务下仍有条目 → 409 MODEL_003（须先删除全部条目）。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Param		id	path		int	true	"服务 ID"
//	@Success	200	{object}	object{message=string}
//	@Failure	404	{object}	object{code=string,message=string,request_id=string}
//	@Failure	409	{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-services/{id} [delete]
//	@Security	BearerAuth
func (h *ModelCfgHandler) DeleteService(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型服务不存在")
		return
	}
	if err := h.svc.DeleteService(c.Request.Context(), middleware.UserID(c), id, c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已删除"})
}

// TestConnection POST /api/v1/admin/platform/model-services/{id}/test：
// 响应 {chat: ok/err…, embedding: …, rerank: …}，仅含该服务已配置的用途。
//
//	@Summary	模型服务连通性测试（管理员）
//	@Description	连通性测试：逐个用途（chat/embedding/rerank）发一次最小请求，响应仅包含该服务已配置的用途，值为 "ok" 或 "err: <原因>"。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Param		id	path		int	true	"服务 ID"
//	@Success	200	{object}	object{chat=string,embedding=string,rerank=string}
//	@Failure	404	{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-services/{id}/test [post]
//	@Security	BearerAuth
func (h *ModelCfgHandler) TestConnection(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型服务不存在")
		return
	}
	result, err := h.svc.TestConnection(c.Request.Context(), middleware.UserID(c), id, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, result)
}

// ListEntries GET /api/v1/admin/platform/model-entries?service_id=&purpose=
//
//	@Summary	模型条目列表（管理员）
//	@Description	模型条目列表。purpose 取值 chat|embedding|rerank，缺省=全部；service_id 按服务筛选。is_default 表示该用途唯一默认条目。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Param		service_id	query		int		false	"按服务筛选"
//	@Param		purpose		query		string	false	"按用途筛选：chat|embedding|rerank"
//	@Success	200			{object}	object{items=[]service.ModelEntryItem}
//	@Failure	422			{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-entries [get]
//	@Security	BearerAuth
func (h *ModelCfgHandler) ListEntries(c *gin.Context) {
	serviceID, _ := strconv.ParseInt(c.Query("service_id"), 10, 64)
	var purpose int16
	if p, ok := parsePurpose(c.Query("purpose")); ok {
		purpose = p
	} else if c.Query("purpose") != "" {
		httpx.Fail(c, httpx.CodeValidation, "purpose 取值仅 chat|embedding|rerank")
		return
	}
	items, err := h.svc.ListEntries(c.Request.Context(), serviceID, purpose)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

type createModelEntryReq struct {
	ServiceID int64          `json:"service_id" binding:"required"`
	Purpose   string         `json:"purpose" binding:"required"`
	ModelName string         `json:"model_name" binding:"required"`
	Params    map[string]any `json:"params"`
	IsDefault bool           `json:"is_default"`
}

// CreateEntry POST /api/v1/admin/platform/model-entries。
//
//	@Summary	新建模型条目（管理员）
//	@Description	新建模型条目。purpose: chat|embedding|rerank；params 为模型参数 JSON（temperature/top_p/dimensions/top_n 等）；is_default=true 直接设为该用途默认。
//	@Description
//	@Description	支持不同维度的 embedding 模型；建议在 params.dimensions 显式声明实际输出维度（1～16000），未声明时以首批返回向量长度为准并校验整批一致。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		body	body	createModelEntryReq	true	"条目定义"
//	@Success	201		{object}	service.ModelEntryItem
//	@Failure	422		{object}	object{code=string,message=string,request_id=string}
//	@Failure	404	{object}	httpx.ErrorBody	"NOT_FOUND：服务不存在"
//	@Router		/api/v1/admin/platform/model-entries [post]
//	@Security	BearerAuth
func (h *ModelCfgHandler) CreateEntry(c *gin.Context) {
	var req createModelEntryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "service_id、purpose 与 model_name 不能为空")
		return
	}
	item, err := h.svc.CreateEntry(c.Request.Context(), middleware.UserID(c), req.ServiceID, req.Purpose, req.ModelName, marshalParams(req.Params), req.IsDefault, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.Created(c, item)
}

type patchModelEntryReq struct {
	Purpose   *string        `json:"purpose"`
	ModelName *string        `json:"model_name"`
	Params    map[string]any `json:"params"`
	IsDefault *bool          `json:"is_default"`
}

// UpdateEntry PATCH /api/v1/admin/platform/model-entries/{id}：is_default=true 切换默认。
//
//	@Summary	修改模型条目（管理员）
//	@Description	修改模型条目，字段缺省不修改；is_default=true 切换该用途默认（同用途仅一条默认，原默认自动让位）。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int	true	"条目 ID"
//	@Param		body	body		patchModelEntryReq	true	"待修改字段（均可缺省）"
//	@Success	200		{object}	service.ModelEntryItem
//	@Failure	404		{object}	object{code=string,message=string,request_id=string}
//	@Failure	422		{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-entries/{id} [patch]
//	@Security	BearerAuth
func (h *ModelCfgHandler) UpdateEntry(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型条目不存在")
		return
	}
	var req patchModelEntryReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请求体非法")
		return
	}
	var paramsPtr *string
	if req.Params != nil {
		p := marshalParams(req.Params)
		paramsPtr = &p
	}
	item, err := h.svc.UpdateEntry(c.Request.Context(), middleware.UserID(c), id, req.Purpose, req.ModelName, paramsPtr, req.IsDefault, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// DeleteEntry DELETE /api/v1/admin/platform/model-entries/{id}：默认条目 → 422 MODEL_002。
//
//	@Summary	删除模型条目（管理员）
//	@Description	删除模型条目。
//	@Description
//	@Description	保护规则：默认条目不可删 → 422 MODEL_002（须先把默认切到其他条目）。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Param		id	path		int	true	"条目 ID"
//	@Success	200	{object}	object{message=string}
//	@Failure	404	{object}	object{code=string,message=string,request_id=string}
//	@Failure	422	{object}	object{code=string,message=string,request_id=string}
//	@Router		/api/v1/admin/platform/model-entries/{id} [delete]
//	@Security	BearerAuth
func (h *ModelCfgHandler) DeleteEntry(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型条目不存在")
		return
	}
	if err := h.svc.DeleteEntry(c.Request.Context(), middleware.UserID(c), id, c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已删除"})
}

// ================= 知识库级模型配置（二期：重排覆盖） =================

// GetKBRerankConfig GET /api/v1/kbs/{kb}/model-config
//
//	@Summary	知识库重排模型配置（管理员）
//	@Description	返回知识库当前 rerank 覆盖（null=跟随全局默认）与可选的 rerank 条目列表。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Param		kb	path		integer	true	"知识库 ID"
//	@Success	200	{object}	service.KBRerankConfig
//	@Failure	404	{object}	httpx.ErrorBody	"知识库不存在"
//	@Router		/api/v1/kbs/{kb}/model-config [get]
//	@Security	BearerAuth
func (h *ModelCfgHandler) GetKBRerankConfig(c *gin.Context) {
	cfg, err := h.svc.GetKBRerankConfig(c.Request.Context(), middleware.KBID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, cfg)
}

type updateKBRerankConfigReq struct {
	// RerankEntryID null/缺省 = 清空覆盖，跟随全局默认
	RerankEntryID *int64 `json:"rerank_entry_id"`
}

// UpdateKBRerankConfig PATCH /api/v1/kbs/{kb}/model-config
//
//	@Summary	设置知识库重排模型（管理员）
//	@Description	设置/清空知识库级 rerank 覆盖：rerank_entry_id=null 表示跟随全局默认。
//	@Description
//	@Description	仅允许启用中的系统 rerank 条目；查询期生效，无需重建索引。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		kb		path	integer						true	"知识库 ID"
//	@Param		body	body	updateKBRerankConfigReq		true	"重排条目 ID（null=清空）"
//	@Success	200		{object}	object{message=string}
//	@Failure	404		{object}	httpx.ErrorBody	"知识库或模型条目不存在"
//	@Failure	422		{object}	httpx.ErrorBody	"条目用途非 rerank / 服务未启用"
//	@Router		/api/v1/kbs/{kb}/model-config [patch]
//	@Security	BearerAuth
func (h *ModelCfgHandler) UpdateKBRerankConfig(c *gin.Context) {
	var req updateKBRerankConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请求体非法")
		return
	}
	if err := h.svc.UpdateKBRerankConfig(
		c.Request.Context(), middleware.UserID(c), middleware.KBID(c), req.RerankEntryID, c.ClientIP(),
	); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已保存"})
}

// ================= 知识库级向量模型配置（三期） =================

// GetKBEmbeddingConfig GET /api/v1/kbs/{kb}/embedding-config
//
//	@Summary	知识库向量模型配置（管理员）
//	@Description	返回知识库当前 embedding 覆盖（null=跟随全局默认）、可选条目与待重建分块数。
//	@Description
//	@Description	向量按模型条目与维度隔离，支持 768/1024/1536 等不同维度；切换后需重建索引，旧向量不参与新模型检索。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Produce	json
//	@Param		kb	path		integer	true	"知识库 ID"
//	@Success	200	{object}	service.KBEmbeddingConfig
//	@Failure	404	{object}	httpx.ErrorBody	"知识库不存在"
//	@Router		/api/v1/kbs/{kb}/embedding-config [get]
//	@Security	BearerAuth
func (h *ModelCfgHandler) GetKBEmbeddingConfig(c *gin.Context) {
	cfg, err := h.svc.GetKBEmbeddingConfig(c.Request.Context(), middleware.KBID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, cfg)
}

type updateKBEmbeddingConfigReq struct {
	// EmbeddingEntryID null/缺省 = 清空覆盖，跟随全局默认
	EmbeddingEntryID *int64 `json:"embedding_entry_id"`
}

// UpdateKBEmbeddingConfig PATCH /api/v1/kbs/{kb}/embedding-config
//
//	@Summary	设置知识库向量模型（管理员）
//	@Description	设置/清空知识库级 embedding 覆盖：embedding_entry_id=null 表示跟随全局默认。
//	@Description
//	@Description	仅允许启用中的系统 embedding 条目；dimensions 可省略，显式配置时须为 1～16000。切换后需重建索引。
//	@Description
//	@Description	权限：管理员。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		kb		path	integer							true	"知识库 ID"
//	@Param		body	body	updateKBEmbeddingConfigReq		true	"向量条目 ID（null=清空）"
//	@Success	200		{object}	object{message=string}
//	@Failure	404		{object}	httpx.ErrorBody	"知识库或模型条目不存在"
//	@Failure	422		{object}	httpx.ErrorBody	"用途非 embedding / 服务未启用 / dimensions 非法"
//	@Router		/api/v1/kbs/{kb}/embedding-config [patch]
//	@Security	BearerAuth
func (h *ModelCfgHandler) UpdateKBEmbeddingConfig(c *gin.Context) {
	var req updateKBEmbeddingConfigReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请求体非法")
		return
	}
	if err := h.svc.UpdateKBEmbeddingConfig(
		c.Request.Context(), middleware.UserID(c), middleware.KBID(c), req.EmbeddingEntryID, c.ClientIP(),
	); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已保存"})
}

// ================= 对话模型选择（一期）：系统 + 我的模型 =================

// ListChatModels GET /api/v1/chat-models
//
//	@Summary	对话模型目录（系统 + 我的）
//	@Description	当前用户可选的对话模型：system=管理员配置且启用的对话条目；mine=用户自己添加的模型。
//	@Description
//	@Description	权限：登录用户。
//	@Tags		model-config
//	@Produce	json
//	@Success	200	{object}	service.ChatModelCatalog
//	@Failure	401	{object}	httpx.ErrorBody	"未登录 / token 失效"
//	@Router		/api/v1/chat-models [get]
//	@Security	BearerAuth
func (h *ModelCfgHandler) ListChatModels(c *gin.Context) {
	catalog, err := h.svc.ListChatModels(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, catalog)
}

// ListMyChatModels GET /api/v1/me/chat-models
//
//	@Summary	我的对话模型列表
//	@Description	当前用户创建的对话模型（管理页用，含 Base URL / 参数 / 时间；API Key 永不回显）。
//	@Description
//	@Description	权限：登录用户。
//	@Tags		model-config
//	@Produce	json
//	@Success	200	{object}	object{items=[]service.UserChatModelItem}
//	@Router		/api/v1/me/chat-models [get]
//	@Security	BearerAuth
func (h *ModelCfgHandler) ListMyChatModels(c *gin.Context) {
	items, err := h.svc.ListUserChatModels(c.Request.Context(), middleware.UserID(c))
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"items": items})
}

type createMyChatModelReq struct {
	Name      string         `json:"name" binding:"required"`
	BaseURL   string         `json:"base_url" binding:"required"`
	APIKey    string         `json:"api_key" binding:"required"`
	ModelName string         `json:"model_name" binding:"required"`
	Params    map[string]any `json:"params"`
}

// CreateMyChatModel POST /api/v1/me/chat-models
//
//	@Summary	添加我的对话模型
//	@Description	创建用户私有对话模型（服务 + chat 条目）。API Key 加密落库、永不回显；Base URL 禁止内网/本机地址。
//	@Description
//	@Description	权限：登录用户；单用户最多 10 个。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		body	body	createMyChatModelReq	true	"模型定义"
//	@Success	201		{object}	service.UserChatModelItem
//	@Failure	422		{object}	httpx.ErrorBody	"字段非法 / Base URL 被拒绝"
//	@Failure	409		{object}	httpx.ErrorBody	"自定义模型数量超限（MODEL_005）"
//	@Router		/api/v1/me/chat-models [post]
//	@Security	BearerAuth
func (h *ModelCfgHandler) CreateMyChatModel(c *gin.Context) {
	var req createMyChatModelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "name、base_url、api_key 与 model_name 不能为空")
		return
	}
	item, err := h.svc.CreateUserChatModel(
		c.Request.Context(), middleware.UserID(c), req.Name, req.BaseURL,
		req.APIKey, req.ModelName, marshalParams(req.Params), c.ClientIP(),
	)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.Created(c, item)
}

type patchMyChatModelReq struct {
	Name      *string        `json:"name"`
	BaseURL   *string        `json:"base_url"`
	APIKey    *string        `json:"api_key"`
	ModelName *string        `json:"model_name"`
	Params    map[string]any `json:"params"`
}

// UpdateMyChatModel PATCH /api/v1/me/chat-models/{id}
//
//	@Summary	修改我的对话模型
//	@Description	字段缺省不修改；api_key 缺省不修改。
//	@Description
//	@Description	权限：模型所有者；他人模型统一 404。
//	@Tags		model-config
//	@Accept		json
//	@Produce	json
//	@Param		id		path		int						true	"模型条目 ID"
//	@Param		body	body		patchMyChatModelReq		true	"待修改字段"
//	@Success	200		{object}	service.UserChatModelItem
//	@Failure	404		{object}	httpx.ErrorBody	"模型不存在或不属于当前用户"
//	@Failure	422		{object}	httpx.ErrorBody	"字段非法"
//	@Router		/api/v1/me/chat-models/{id} [patch]
//	@Security	BearerAuth
func (h *ModelCfgHandler) UpdateMyChatModel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型不存在")
		return
	}
	var req patchMyChatModelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Fail(c, httpx.CodeValidation, "请求体非法")
		return
	}
	var paramsPtr *string
	if req.Params != nil {
		p := marshalParams(req.Params)
		paramsPtr = &p
	}
	item, err := h.svc.UpdateUserChatModel(
		c.Request.Context(), middleware.UserID(c), id,
		req.Name, req.BaseURL, req.APIKey, req.ModelName, paramsPtr, c.ClientIP(),
	)
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, item)
}

// DeleteMyChatModel DELETE /api/v1/me/chat-models/{id}
//
//	@Summary	删除我的对话模型
//	@Description	删除模型服务（条目级联）。历史回答保留，模型条目外键置空。
//	@Description
//	@Description	权限：模型所有者；他人模型统一 404。
//	@Tags		model-config
//	@Produce	json
//	@Param		id	path		int	true	"模型条目 ID"
//	@Success	200	{object}	object{message=string}
//	@Failure	404	{object}	httpx.ErrorBody	"模型不存在或不属于当前用户"
//	@Router		/api/v1/me/chat-models/{id} [delete]
//	@Security	BearerAuth
func (h *ModelCfgHandler) DeleteMyChatModel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型不存在")
		return
	}
	if err := h.svc.DeleteUserChatModel(c.Request.Context(), middleware.UserID(c), id, c.ClientIP()); err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"message": "已删除"})
}

// TestMyChatModel POST /api/v1/me/chat-models/{id}/test
//
//	@Summary	测试我的对话模型
//	@Description	对用户私有模型发一次最小对话请求，返回 {"chat":"ok"} 或 {"chat":"err: 原因"}。
//	@Description
//	@Description	权限：模型所有者；他人模型统一 404。
//	@Tags		model-config
//	@Produce	json
//	@Param		id	path		int	true	"模型条目 ID"
//	@Success	200	{object}	object{chat=string}
//	@Failure	404	{object}	httpx.ErrorBody	"模型不存在或不属于当前用户"
//	@Router		/api/v1/me/chat-models/{id}/test [post]
//	@Security	BearerAuth
func (h *ModelCfgHandler) TestMyChatModel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.FailWith(c, http.StatusNotFound, httpx.CodeNotFound, "模型不存在")
		return
	}
	result, err := h.svc.TestUserChatModel(c.Request.Context(), middleware.UserID(c), id, c.ClientIP())
	if err != nil {
		httpx.FailServiceError(c, err)
		return
	}
	httpx.OK(c, gin.H{"chat": result})
}

func parsePurpose(s string) (int16, bool) {
	return model.ParseModelPurpose(s)
}

// marshalParams 把 params 对象序列化为 JSON 字符串（空对象 → "{}"）。
func marshalParams(m map[string]any) string {
	if len(m) == 0 {
		return "{}"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}
