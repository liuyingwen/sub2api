//go:build embed || unit

package web

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

// nestedAppPrefixes 列出随前端一起打包、以独立静态站点形式放在 dist 子目录下的子应用。
// 它们有自己的 index.html，由 sub2api 页面以同源 iframe 嵌入（例如创作者平台的生图工作台）。
var nestedAppPrefixes = []string{
	"creator/image/",
}

type nestedAppTarget int

const (
	nestedAppNone     nestedAppTarget = iota
	nestedAppRedirect                 // 子应用根路径缺少结尾斜杠，需要重定向，否则相对资源路径会解析错
	nestedAppIndex                    // 子应用页面，返回子目录中的 index.html
	nestedAppAsset                    // 子应用静态资源
)

// resolveNestedApp 判断 cleanPath（不含前导斜杠）是否属于子应用，并给出处理方式与目标文件。
func resolveNestedApp(cleanPath string) (nestedAppTarget, string) {
	for _, prefix := range nestedAppPrefixes {
		root := strings.TrimSuffix(prefix, "/")
		if cleanPath == root {
			return nestedAppRedirect, "/" + prefix
		}
		if !strings.HasPrefix(cleanPath, prefix) {
			continue
		}
		switch {
		case strings.HasSuffix(cleanPath, "/"):
			return nestedAppIndex, cleanPath + "index.html"
		case path.Base(cleanPath) == "index.html":
			return nestedAppIndex, cleanPath
		case path.Ext(cleanPath) == "":
			// 例如 creator/image/en：按目录处理
			return nestedAppIndex, cleanPath + "/index.html"
		default:
			return nestedAppAsset, cleanPath
		}
	}
	return nestedAppNone, ""
}

// allowSameOriginFraming 放开子应用页面的同源 iframe 嵌入。全局安全头默认
// X-Frame-Options: DENY 与 frame-ancestors 'none'，这里只对子应用页面改为同源。
func allowSameOriginFraming(header http.Header) {
	if header == nil {
		return
	}
	header.Set("X-Frame-Options", "SAMEORIGIN")
	csp := header.Get("Content-Security-Policy")
	if csp == "" {
		return
	}
	csp = setCSPDirective(csp, "frame-ancestors", "'self'")
	// 子应用会 fetch 自己生成的 data:/blob: 图片（下载、编辑、打包），全站的 connect-src 未放行这两种
	csp = addCSPSources(csp, "connect-src", "data:", "blob:")
	header.Set("Content-Security-Policy", csp)
}

// addCSPSources 给 CSP 中已有的指令追加来源（已有的不重复追加）；指令不存在时不改动，
// 以免新增的指令反而比回退到的 default-src 更严格。
func addCSPSources(policy, directive string, sources ...string) string {
	parts := strings.Split(policy, ";")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		fields := strings.Fields(trimmed)
		if strings.ToLower(fields[0]) == directive {
			for _, source := range sources {
				if !containsFold(fields[1:], source) {
					fields = append(fields, source)
				}
			}
			trimmed = strings.Join(fields, " ")
		}
		out = append(out, trimmed)
	}
	return strings.Join(out, "; ")
}

func containsFold(values []string, target string) bool {
	for _, value := range values {
		if strings.EqualFold(value, target) {
			return true
		}
	}
	return false
}

// setCSPDirective 把 CSP 中指定指令的取值替换为 value，指令不存在时追加。
func setCSPDirective(policy, directive, value string) string {
	parts := strings.Split(policy, ";")
	found := false
	out := make([]string, 0, len(parts)+1)
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		name := strings.ToLower(strings.Fields(trimmed)[0])
		if name == directive {
			if !found {
				out = append(out, directive+" "+value)
				found = true
			}
			continue
		}
		out = append(out, trimmed)
	}
	if !found {
		out = append(out, directive+" "+value)
	}
	return strings.Join(out, "; ")
}

// serveNestedApp 处理打包在 dist 子目录中的独立子应用（见 nestedAppPrefixes）。
// 返回 true 表示请求已处理。子应用页面不注入 sub2api 设置，允许同源 iframe 嵌入；
// 子应用内不存在的路径返回 404，而不是回落到 sub2api 的 SPA 首页。
func serveNestedApp(c *gin.Context, distFS fs.FS, fileServer http.Handler, cleanPath string) bool {
	target, file := resolveNestedApp(cleanPath)
	switch target {
	case nestedAppNone:
		return false
	case nestedAppRedirect:
		location := file
		if c.Request.URL.RawQuery != "" {
			location += "?" + c.Request.URL.RawQuery
		}
		c.Redirect(http.StatusMovedPermanently, location)
		c.Abort()
		return true
	case nestedAppIndex:
		content, err := fs.ReadFile(distFS, file)
		if err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return true
		}
		allowSameOriginFraming(c.Writer.Header())
		c.Header("Cache-Control", "no-cache")
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
		c.Abort()
		return true
	default:
		f, err := distFS.Open(file)
		if err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return true
		}
		_ = f.Close()
		applyStaticAssetCacheHeaders(c.Writer.Header(), file)
		fileServer.ServeHTTP(c.Writer, c.Request)
		c.Abort()
		return true
	}
}

// isRegularFile 判断 dist 中是否存在该文件。目录（例如子应用所在的 creator/）不算，
// 以免 http.FileServer 把 SPA 路由 /creator 重定向成 /creator/。
func isRegularFile(distFS fs.FS, name string) bool {
	info, err := fs.Stat(distFS, name)
	return err == nil && !info.IsDir()
}
