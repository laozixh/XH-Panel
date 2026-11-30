package router

import (
	"mime"
	"strings"
	"sun-panel/global"
	// "sun-panel/router/admin"
	"sun-panel/router/openness"
	"sun-panel/router/panel"
	"sun-panel/router/system"

	"github.com/gin-gonic/gin"
)

// 初始化总路由
func InitRouters(addr string) error {
	// 动态背景（视频）需要正确的 MIME 类型，避免部分系统/精简镜像缺少映射
	for ext, typ := range map[string]string{
		".mp4":  "video/mp4",
		".webm": "video/webm",
		".ogv":  "video/ogg",
		// 动态网页背景（iframe）里的静态资源。
		// Windows 上 Go 的 mime 包会去查注册表，.js 常被映射成 text/plain，
		// 那样 <script type="module"> 会直接拒绝加载，所以这里显式覆盖。
		".js":    "text/javascript; charset=utf-8",
		".mjs":   "text/javascript; charset=utf-8",
		".css":   "text/css; charset=utf-8",
		".json":  "application/json; charset=utf-8",
		".wasm":  "application/wasm",
		".svg":   "image/svg+xml",
		".png":   "image/png",
		".jpg":   "image/jpeg",
		".jpeg":  "image/jpeg",
		".webp":  "image/webp",
		".gif":   "image/gif",
		".ico":   "image/x-icon",
		".woff":  "font/woff",
		".woff2": "font/woff2",
		".ttf":   "font/ttf",
		".otf":   "font/otf",
	} {
		_ = mime.AddExtensionType(ext, typ)
	}

	router := gin.Default()
	router.Use(webNoCache())
	rootRouter := router.Group("/")
	routerGroup := rootRouter.Group("api")

	// 接口
	system.Init(routerGroup)
	panel.Init(routerGroup)
	openness.Init(routerGroup)

	// WEB文件服务
	{
		webPath := "./web"
		router.StaticFile("/", webPath+"/index.html")
		router.StaticFile("/index.html", webPath+"/index.html")
		router.StaticFile("/sw.js", webPath+"/sw.js")
		router.StaticFile("/service-worker.js", webPath+"/service-worker.js")
		router.Static("/assets", webPath+"/assets")
		router.Static("/custom", webPath+"/custom")
		router.StaticFile("/favicon.ico", webPath+"/favicon.ico")
		router.StaticFile("/favicon.svg", webPath+"/favicon.svg")
	}

	// 上传的文件
	sourcePath := global.Config.GetValueString("base", "source_path")
	router.Static(sourcePath[1:], sourcePath)

	global.Logger.Info("XH-Panel is Started.  Listening and serving HTTP on ", addr)
	return router.Run(addr)
}

func webNoCache() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if path == "/" ||
			path == "/index.html" ||
			path == "/sw.js" ||
			path == "/service-worker.js" ||
			path == "/favicon.ico" ||
			path == "/favicon.svg" ||
			strings.HasPrefix(path, "/assets/") ||
			strings.HasPrefix(path, "/custom/") {
			c.Header("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate, max-age=0")
			c.Header("Pragma", "no-cache")
			c.Header("Expires", "0")
			c.Header("Surrogate-Control", "no-store")
			if path == "/" ||
				path == "/index.html" ||
				path == "/sw.js" ||
				path == "/service-worker.js" {
				c.Header("Clear-Site-Data", `"cache"`)
			}
		}
		c.Next()
	}
}
