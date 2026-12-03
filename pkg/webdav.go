package pkg

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/youcd/toolkit/log"
	"golang.org/x/net/webdav"
)

// WebDavHandler 创建一个带基本认证的WebDAV处理器
func WebDavHandler(dir string, username, password string) http.Handler {
	fs := &webdav.Handler{
		FileSystem: webdav.Dir(dir),
		LockSystem: webdav.NewMemLS(), // 使用内存锁系统
		Prefix:     "/",
	}

	// 返回一个包装过的处理函数，实现基本认证
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 检查基本认证
		user, pass, ok := r.BasicAuth()
		if !ok || user != username || pass != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="Restricted"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		// 认证通过，执行WebDAV操作
		fs.ServeHTTP(w, r)
	})
}

// StartWebDavServer 启动带基本认证的WebDAV服务器
func StartWebDavServer(dir, username, password, port string) error {
	handler := WebDavHandler(dir, username, password)

	server := &http.Server{
		Addr:              GetIP() + ":" + port,
		ReadHeaderTimeout: 10 * time.Second,
		Handler:           handler,
	}
	log.WithCtx(context.Background()).Infof("Starting WebDAV server on %s:%s with basic auth", GetIP(), port)
	log.WithCtx(context.Background()).Infof("Directory: %s", dir)
	log.WithCtx(context.Background()).Infof("Username: %s", username)
	return fmt.Errorf("webdav server: %w", server.ListenAndServe())
}
