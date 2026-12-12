package handler

import (
	"github.com/gin-gonic/gin"
	"huabutv/backend/internal/service"
	"net/http"
	"strconv"
)

func RegisterMediaExtensionRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/admin/settings/oss/r2", func(c *gin.Context) {
		u, e := currentUser(c, svc)
		if e != nil {
			failService(c, e)
			return
		}
		v, e := svc.SavedR2Setting(u)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, gin.H{"setting": v})
	})
	r.PATCH("/admin/settings/oss/r2", func(c *gin.Context) {
		u, e := currentUser(c, svc)
		if e != nil {
			failService(c, e)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req service.OSSSettingRequest
		if e = c.ShouldBindJSON(&req); e != nil {
			fail(c, 400, e)
			return
		}
		v, e := svc.SaveR2Setting(u, req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, gin.H{"setting": v})
	})
	r.POST("/admin/settings/oss/r2/test", func(c *gin.Context) {
		u, e := currentUser(c, svc)
		if e != nil {
			failService(c, e)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req service.OSSSettingRequest
		if e = c.ShouldBindJSON(&req); e != nil {
			fail(c, 400, e)
			return
		}
		v, e := svc.TestR2Setting(u, req)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, v)
	})
	r.POST("/admin/settings/oss/r2/activate", func(c *gin.Context) {
		u, e := currentUser(c, svc)
		if e != nil {
			failService(c, e)
			return
		}
		v, e := svc.ActivateR2Setting(u)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, gin.H{"setting": v})
	})
	r.POST("/admin/settings/oss/aliyun/restore", func(c *gin.Context) {
		u, e := currentUser(c, svc)
		if e != nil {
			failService(c, e)
			return
		}
		v, e := svc.RestoreAliyunSetting(u)
		if e != nil {
			failService(c, e)
			return
		}
		ok(c, gin.H{"setting": v})
	})
	r.GET("/resources/delivery-policy", func(c *gin.Context) {
		if _, err := currentUser(c, svc); err != nil {
			failService(c, err)
			return
		}
		p, err := svc.MediaDeliveryPolicy()
		if err != nil {
			failService(c, err)
			return
		}
		c.Header("Cache-Control", "private, no-store")
		ok(c, p)
	})
	relay := func(c *gin.Context) {
		d, err := svc.PrepareMediaRelay(c.Request.Context(), c.Param("id"), c.Query("expires"), c.Query("signature"), resourceAccessOptions(c), c.GetHeader("Range"), c.Request.Method == http.MethodHead)
		if err != nil {
			failService(c, err)
			return
		}
		if c.Request.Method == http.MethodHead && d.Stream != nil {
			defer d.Stream.Body.Close()
			c.Header("Content-Type", d.Resource.MimeType)
			c.Header("Content-Length", strconv.FormatInt(d.Stream.ContentLength, 10))
			c.Header("Accept-Ranges", "bytes")
			c.Header("Cache-Control", "private, no-store")
			if d.Stream.ContentRange != "" {
				c.Header("Content-Range", d.Stream.ContentRange)
			}
			c.Status(d.Stream.StatusCode)
			return
		}
		serveResourceDelivery(c, d, "private, no-store", "")
	}
	r.GET("/public/resources/:id/relay", relay)
	r.HEAD("/public/resources/:id/relay", relay)
}
