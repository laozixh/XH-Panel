package panel

import (
	"sun-panel/api/api_v1"
	"sun-panel/api/api_v1/middleware"

	"github.com/gin-gonic/gin"
)

func InitWebBackground(router *gin.RouterGroup) {
	webBackground := api_v1.ApiGroupApp.ApiPanel.WebBackground
	r := router.Group("", middleware.LoginInterceptor)
	{
		r.POST("/panel/webBackground/list", webBackground.List)
		r.POST("/panel/webBackground/install", webBackground.Install)
		r.POST("/panel/webBackground/setEntry", webBackground.SetEntry)
		r.POST("/panel/webBackground/delete", webBackground.Delete)
		r.POST("/panel/webBackground/builtinSettings/get", webBackground.GetBuiltinSettings)
		r.POST("/panel/webBackground/builtinSettings/save", webBackground.SaveBuiltinSettings)
	}
}
