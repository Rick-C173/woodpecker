// Package jwt JWT 签发与解析（HS256）。
// claims：sub=用户ID、role=管理员角色(0/1/2)、adm=兼容布尔、ver=users.token_version
// （禁用/改密/角色变更即失效，见 API 设计 §1）。
package jwt

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"woodpecker/internal/model"
)

var (
	ErrTokenInvalid = errors.New("token 无效")
	ErrTokenExpired = errors.New("token 已过期")
)

type Issuer struct {
	secret []byte
	ttl    time.Duration
}

func NewIssuer(secret string, ttl time.Duration) *Issuer {
	return &Issuer{secret: []byte(secret), ttl: ttl}
}

func (i *Issuer) Issue(u *model.User) (string, error) {
	role := u.EffectiveAdminRole()
	claims := jwt.MapClaims{
		"sub":  fmt.Sprint(u.ID),
		"role": role,
		"adm":  role != model.UserRoleUser, // 兼容旧前端/中间件
		"ver":  u.TokenVersion,
		"exp":  time.Now().Add(i.ttl).Unix(),
		"iat":  time.Now().Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(i.secret)
}

func (i *Issuer) Parse(tokenStr string) (*Claims, error) {
	t, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, ErrTokenInvalid
		}
		return i.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, ErrTokenInvalid
	}
	mc, ok := t.Claims.(jwt.MapClaims)
	if !ok || !t.Valid {
		return nil, ErrTokenInvalid
	}
	sub, _ := mc["sub"].(string)
	adm, _ := mc["adm"].(bool)
	roleF, _ := mc["role"].(float64)
	role := int16(roleF)
	if role == 0 && adm {
		// 迁移前签发的旧 token：只有 adm=true，按后台管理员处理；token_version 迁移后失效。
		role = model.UserRoleSysAdmin
	}
	verF, _ := mc["ver"].(float64)
	id, err := parseID(sub)
	if err != nil {
		return nil, ErrTokenInvalid
	}
	return &Claims{UserID: id, AdminRole: role, IsAdmin: role != 0, TokenVersion: int(verF)}, nil
}

type Claims struct {
	UserID       int64
	AdminRole    int16
	IsAdmin      bool // 兼容字段：AdminRole != 0
	TokenVersion int
}

func parseID(s string) (int64, error) {
	var id int64
	_, err := fmt.Sscanf(s, "%d", &id)
	return id, err
}
