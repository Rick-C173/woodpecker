package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 上传请求体超过硬上限 → 413，且在 multipart 解析阶段就被 MaxBytesReader 截断。
func TestUploadRejectsOversizedBody(t *testing.T) {
	old := uploadBodyLimit
	uploadBodyLimit = 1024
	t.Cleanup(func() { uploadBodyLimit = old })

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/upload", NewDocumentHandler(nil).CreateUpload)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("files[]", "big.md")
	require.NoError(t, err)
	_, err = fw.Write(bytes.Repeat([]byte("x"), 8<<10))
	require.NoError(t, err)
	assert.NoError(t, w.Close())

	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	assert.Contains(t, rec.Body.String(), "DOC_001")
}

// 部署契约守卫：反代 nginx 的 client_max_body_size 不得小于后端上传硬上限（50×5MB+1MB）。
// 此前 web/nginx.conf 配成 50m，导致 compose 部署下 >50MB 的合法批量上传被 nginx 413 提前拒绝。
func TestNginxUploadBodySizeCoversBackendLimit(t *testing.T) {
	re := regexp.MustCompile(`(?m)^\s*client_max_body_size\s+(\d+)([kKmMgG]?)\s*;`)
	for _, rel := range []string{
		"../../web/nginx.conf",
		"../../scripts/deploy/nginx/woodpecker.conf.template",
	} {
		raw, err := os.ReadFile(rel)
		require.NoError(t, err, rel)
		m := re.FindStringSubmatch(string(raw))
		require.NotNil(t, m, "%s 应配置 client_max_body_size", rel)
		n, err := strconv.ParseInt(m[1], 10, 64)
		require.NoError(t, err)
		var mult int64 = 1
		switch strings.ToLower(m[2]) {
		case "k":
			mult = 1 << 10
		case "m":
			mult = 1 << 20
		case "g":
			mult = 1 << 30
		}
		assert.GreaterOrEqual(t, n*mult, int64(maxUploadBodyBytes),
			"%s 的 client_max_body_size(%d bytes) 小于后端上传上限 %d bytes", rel, n*mult, maxUploadBodyBytes)
	}
}
