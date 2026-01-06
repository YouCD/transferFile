package main

import (
	"context"
	"flag"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dustin/go-humanize"
)

// fileHandler
//
//	@Description: 单独文件的 handler
//	@param writer
//	@param request
func fileHandler(writer http.ResponseWriter, request *http.Request) {
	http.ServeFile(writer, request, fileOrDir)
}

// getWgetCMD
//
//	@Description: 生成 wget 命令
func getWgetCMD() {
	ip := GetIP()
	switch {
	case IsDir(fileOrDir):
		if !strings.HasSuffix(fileOrDir, "/") {
			fileOrDir += "/"
		}
		err := filepath.Walk(fileOrDir,
			func(path string, info os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				if !IsDir(path) {
					fmt.Println(fmt.Sprintf("wget http://%s:%s/%s", ip, port, strings.ReplaceAll(path, fileOrDir, "")))
				}
				return nil
			})
		if err != nil {
			log.Println(err)
		}
	case !IsDir(fileOrDir):
		base := path.Base(fileOrDir)
		fmt.Println(fmt.Sprintf("wget http://%s:%s/%s", ip, port, base))

	}
}

// mdlwr
//
//	@Description: 文件或文件夹的中间件
//	@param h
//	@return http.Handler
func mdlwr(h http.Handler) http.Handler {
	switch {
	case IsDir(fileOrDir):
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			h.ServeHTTP(w, r)
			if !keep {
				shutdownFlag = true
			}
		})

	case !IsDir(fileOrDir):
		base := path.Base(fileOrDir)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment;filename="+base)
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0, post-check=0, pre-check=0")
			h.ServeHTTP(w, r)
			if !keep {
				shutdownFlag = true
			}
		})
	}

	return nil
}

// customFileServer creates a custom file server that mimics http.FileServer but with enhanced directory browsing
func customFileServer(root http.FileSystem) http.Handler {
	fmt.Println("正在启动文件服务")
	return &customHandler{root: root}
}

// customHandler implements the http.Handler interface
type customHandler struct {
	root http.FileSystem
}

func (h *customHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upath := r.URL.Path
	if !strings.HasPrefix(upath, "/") {
		upath = "/" + upath
		r.URL.Path = upath
	}
	serveFile(w, r, h.root, path.Clean(upath))
}

// serveFile serves the file or directory at the given path
func serveFile(w http.ResponseWriter, r *http.Request, fs http.FileSystem, name string) {
	f, err := fs.Open(name)
	if err != nil {
		msg, code := toHTTPError(err)
		http.Error(w, msg, code)
		return
	}
	defer f.Close()

	d, err := f.Stat()
	if err != nil {
		msg, code := toHTTPError(err)
		http.Error(w, msg, code)
		return
	}

	if d.IsDir() {
		// Try to redirect if the directory name doesn't end in a slash
		if !strings.HasSuffix(r.URL.Path, "/") {
			http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			return
		}

		// Serve directory index
		serveDirectory(w, r, f, name)
		return
	}

	// Serve the file
	http.ServeContent(w, r, d.Name(), d.ModTime(), f.(io.ReadSeeker))
}

// serveDirectory serves an index of the directory
func serveDirectory(w http.ResponseWriter, r *http.Request, f http.File, name string) {
	dirs, err := f.Readdir(-1)
	if err != nil {
		// Failed to read directory, return an error
		msg, code := toHTTPError(err)
		http.Error(w, msg, code)
		return
	}

	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name() < dirs[j].Name() })

	// Generate HTML directory listing
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, "<!DOCTYPE html>\n"+
		"<html>\n"+
		"<head>\n"+
		"<title>Index of %s</title>\n"+
		"<style>\n"+
		"body { font-family: Arial, sans-serif; margin: 40px; }\n"+
		".directory { font-weight: bold; color: #0066cc; }\n"+
		".file { color: #333; }\n"+
		"td.size, th.size { text-align: center; }\n"+
		"table { width: 100%%; border-collapse: collapse; }\n"+
		"th, td { padding: 8px; text-align: left; border-bottom: 1px solid #ddd; }\n"+
		"</style>\n"+
		"</head>\n"+
		"<body>\n"+
		"<h1>Index of %s</h1>\n"+
		"<table>\n"+
		"<thead>\n"+
		"<tr>\n"+
		"<th>Name</th>\n"+
		"<th class=\"size\">Size</th>\n"+
		"<th>Type</th>\n"+
		"<th>Modified</th>\n"+
		"</tr>\n"+
		"</thead>\n"+
		"<tbody>\n", html.EscapeString(name), html.EscapeString(name))

	// Add parent directory link if not at root
	if r.URL.Path != "/" && r.URL.Path != "" {
		parentDir := "../"
		fmt.Fprintf(w, "<tr><td><a class=\"directory\" href=\"%s\">%s</a></td><td class=\"size\">-</td><td>Directory</td><td>%s</td></tr>\n",
			parentDir, "..", "-")
	}

	for _, d := range dirs {
		name := d.Name()
		url := html.EscapeString(name)
		if d.IsDir() {
			url += "/"
			fmt.Fprintf(w, "<tr><td><a class=\"directory\" href=\"%s\">%s/</a></td><td class=\"size\">-</td><td>Directory</td><td>%s</td></tr>\n",
				url, html.EscapeString(name), d.ModTime().Format("2006-01-02 15:04:05"))
		} else {
			humanSize := humanize.Bytes(uint64(d.Size()))
			fmt.Fprintf(w, "<tr><td><a class=\"file\" href=\"%s\">%s</a></td><td class=\"size\">%s</td><td>File</td><td>%s</td></tr>\n",
				url, html.EscapeString(name), humanSize, d.ModTime().Format("2006-01-02 15:04:05"))
		}
	}

	fmt.Fprintf(w, "</tbody>\n</table>\n"+
		"<hr>\n"+
		"<address>Custom File Server</address>\n"+
		"</body>\n</html>")
}

// toHTTPError returns the HTTP error code corresponding to the given error
func toHTTPError(err error) (msg string, httpStatus int) {
	if os.IsNotExist(err) {
		return "404 Not Found", http.StatusNotFound
	}
	if os.IsPermission(err) {
		return "403 Forbidden", http.StatusForbidden
	}
	return "500 Internal Server Error", http.StatusInternalServerError
}

func fileDownload() {
	server := NewServer()
	go func() {
		for {
			if shutdownFlag {
				_ = server.Shutdown(context.TODO())
			}
		}
	}()
	if len(flag.Args()) <= 0 {
		fmt.Println("请指定文件或文件夹")
		os.Exit(-1)
	}
	fileOrDir = flag.Args()[0]
	switch {
	case IsDir(fileOrDir):
		// 如果是文件夹默认为 持续运行 不关闭 服务
		keep = true
		handler := customFileServer(http.Dir(fileOrDir))
		http.Handle("/", http.StripPrefix("/", mdlwr(handler)))
	case !IsDir(fileOrDir):
		stat, err := os.Stat(fileOrDir)
		if err != nil {
			fmt.Println(err)
			os.Exit(-1)
		}
		if stat.IsDir() {
			fmt.Println("请指定文件")
			os.Exit(-1)
		}
		http.Handle("/", mdlwr(http.HandlerFunc(fileHandler)))
	}
	log.Printf("listen on http://0.0.0.0:%s", port)
	//生成wget命令
	getWgetCMD()
	if err := server.ListenAndServe(); err != nil {
		fmt.Println(err)
		os.Exit(-1)
	}
}
