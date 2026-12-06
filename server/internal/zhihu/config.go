// Package zhihu 封装知乎开放平台的 OAuth 协议与用户数据接口。
//
// 为什么单独成包：OAuth 换 token、加签 header、分页参数和错误码都属于「外部协议
// 适配」，与业务规则无关；放进 transport 层会让 handler 里堆满 HTTP 细节，
// 放进 service 层又会污染领域模型。这里保持它是纯客户端，只做请求与解析。
package zhihu

import (
	"os"
	"strings"
)

// 默认端点。可通过 Endpoints 覆盖，测试时指向 httptest 服务。
const (
	defaultAuthorizeEndpoint = "https://openapi.zhihu.com/authorize"
	defaultTokenEndpoint     = "https://openapi.zhihu.com/access_token"
	defaultUserEndpoint      = "https://openapi.zhihu.com/user"
	defaultGatewayBase       = "https://developer.zhihu.com"
)

// 内置凭证。
//
// 按项目要求直接写在源码里，保证「独立部署即可用」：容器里没有 .env、
// 没有额外挂载时也能跑通登录。部署到共享环境或要轮换密钥时，用同名环境变量
// 覆盖即可（环境变量优先），不必改代码。
//
// 安全边界：AppKey 与 AccessSecret 只在服务端使用，永远不会出现在
// 前端响应、URL 或日志中。仓库若转为公开，请改用环境变量注入。
const (
	BuiltinAppID        = "1393"
	BuiltinAppKey       = "e7d9733980f840cf87bad77cde6f40b0"         // 知乎 OAuth App Key（项目独立部署使用）
	BuiltinAccessSecret = "3a0ac08091d0d125f1594f795de9838bd8c80347" // 开放平台 Access Secret（已验证可用）
)

// Endpoints 是四个外部地址。默认值即线上地址。
type Endpoints struct {
	Authorize string
	Token     string
	User      string
	Gateway   string
}

// DefaultEndpoints 返回线上地址。
func DefaultEndpoints() Endpoints {
	return Endpoints{
		Authorize: defaultAuthorizeEndpoint,
		Token:     defaultTokenEndpoint,
		User:      defaultUserEndpoint,
		Gateway:   defaultGatewayBase,
	}
}

// Config 是 OAuth 与用户数据接口所需的全部配置。
type Config struct {
	AppID        string
	AppKey       string
	RedirectURI  string // 为空时按请求的 Host/Proto 动态推导
	AccessSecret string // 读取授权用户的关注/创作所必需
	Endpoints    Endpoints
}

// ConfigFromEnv 读取环境变量，缺省回落到源码内置值。
//
//	ZHIHU_OAUTH_APP_ID / ZHIHU_OAUTH_APP_KEY / ZHIHU_OAUTH_REDIRECT_URI
//	ZHIHU_ACCESS_SECRET
//	ZHIHU_API_GATEWAY（可选，指向 mock 网关）
func ConfigFromEnv() Config {
	c := Config{
		AppID:        envOr("ZHIHU_OAUTH_APP_ID", BuiltinAppID),
		AppKey:       envOr("ZHIHU_OAUTH_APP_KEY", BuiltinAppKey),
		RedirectURI:  envOr("ZHIHU_OAUTH_REDIRECT_URI", ""),
		AccessSecret: envOr("ZHIHU_ACCESS_SECRET", BuiltinAccessSecret),
		Endpoints:    DefaultEndpoints(),
	}
	if gw := os.Getenv("ZHIHU_API_GATEWAY"); gw != "" {
		c.Endpoints.Gateway = strings.TrimRight(gw, "/")
	}
	if base := os.Getenv("ZHIHU_OPENAPI_BASE"); base != "" {
		base = strings.TrimRight(base, "/")
		c.Endpoints.Authorize = base + "/authorize"
		c.Endpoints.Token = base + "/access_token"
		c.Endpoints.User = base + "/user"
	}
	return c
}

// OAuthReady 是否具备发起授权与换取 token 的条件。
func (c Config) OAuthReady() bool { return c.AppID != "" && c.AppKey != "" }

// UserDataReady 是否具备读取授权用户关注/创作的条件。
func (c Config) UserDataReady() bool { return c.AccessSecret != "" }

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
