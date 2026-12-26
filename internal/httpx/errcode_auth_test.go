package httpx

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCodeAuthMustChangePasswordValue(t *testing.T) {
	assert.Equal(t, "AUTH_007", CodeAuthMustChangePassword, "首登强制改密码应为契约码 AUTH_007，不是少一位的 AUTH_07")
	assert.Equal(t, http.StatusForbidden, StatusOf(CodeAuthMustChangePassword))
}
