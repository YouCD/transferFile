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

// customMdlwr wraps the handler but excludes upload paths from the content-type override
func customMdlwr(h http.Handler) http.Handler {
	switch {
	case IsDir(fileOrDir):
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// For upload requests, don't set the download headers
			if strings.HasPrefix(r.URL.Path, "/upload") {
				// Don't set content-type headers for upload requests
				h.ServeHTTP(w, r)
			} else {
				// For regular file/directory requests, set the download headers
				w.Header().Set("Content-Type", "application/octet-stream")
				h.ServeHTTP(w, r)
				if !keep {
					shutdownFlag = true
				}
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
	// Handle file deletion
	if r.Method == "DELETE" {
		h.handleDelete(w, r)
		return
	}
	// Handle file upload
	if r.Method == "POST" && strings.HasPrefix(r.URL.Path, "/upload") {
		h.handleUpload(w, r)
		return
	}

	upath := r.URL.Path
	if !strings.HasPrefix(upath, "/") {
		upath = "/" + upath
		r.URL.Path = upath
	}
	serveFile(w, r, h.root, path.Clean(upath))
}

// handleDelete handles file deletion requests
func (h *customHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != "DELETE" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get the file path from URL
	filePath := strings.TrimPrefix(r.URL.Path, "/delete")
	if filePath == "" {
		http.Error(w, "File path not specified", http.StatusBadRequest)
		return
	}

	// Convert to file system path
	rootDir := string(h.root.(http.Dir))
	fsPath := filepath.Join(rootDir, filePath)

	// Check if file exists
	if _, err := os.Stat(fsPath); os.IsNotExist(err) {
		http.Error(w, "File does not exist", http.StatusNotFound)
		return
	}

	// Remove the file or directory
	if err := os.RemoveAll(fsPath); err != nil {
		http.Error(w, "Unable to delete file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Send success response
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "File %s deleted successfully", filePath)
}

// handleUpload handles file upload requests
func (h *customHandler) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse the multipart form
	err := r.ParseMultipartForm(32 << 20) // 32MB max memory
	if err != nil {
		http.Error(w, "Unable to parse form", http.StatusBadRequest)
		return
	}

	file, handler, err := r.FormFile("uploadfile")
	if err != nil {
		http.Error(w, "Error retrieving file: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	// Get the target directory from URL path
	relPath := strings.TrimPrefix(r.URL.Path, "/upload")
	if relPath == "" || relPath == "/" {
		relPath = "/"
	} else {
		relPath = path.Clean("/" + relPath)
	}

	// Convert to file system path
	rootDir := string(h.root.(http.Dir))
	var uploadDir string
	if relPath == "/" {
		uploadDir = rootDir
	} else {
		relPathClean := strings.TrimPrefix(relPath, "/")
		uploadDir = filepath.Join(rootDir, relPathClean)
	}

	// Create the target file
	targetPath := filepath.Join(uploadDir, handler.Filename)

	// Ensure the target directory exists
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		http.Error(w, "Unable to create directory: "+err.Error(), http.StatusInternalServerError)
		return
	}

	dst, err := os.Create(targetPath)
	if err != nil {
		http.Error(w, "Unable to create file: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer dst.Close()

	// Copy the uploaded file to the target
	_, err = io.Copy(dst, file)
	if err != nil {
		http.Error(w, "Error saving file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Redirect back to the directory
	http.Redirect(w, r, relPath, http.StatusSeeOther)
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
		".upload-form { margin: 20px 0; padding: 20px; border: 1px solid #eee; background-color: #f9f9f9; }\n"+
		".upload-form input[type=\"file\"] { margin-right: 10px; }\n"+
		".upload-form input[type=\"submit\"] { padding: 5px 15px; }\n"+
		".delete-btn { background-color: #ff4444; color: white; border: none; padding: 4px 8px; text-decoration: none; cursor: pointer; border-radius: 3px; font-size: 12px; }\n"+
		".delete-btn:hover { background-color: #cc0000; }\n"+
		".actions { text-align: center; }\n"+
		"</style>\n"+
		"<script>\n"+
		"function deleteFile(filePath) {\n"+
		"    if (confirm('确定要删除文件 \"' + filePath + '\" 吗？此操作不可撤销！')) {\n"+
		"        fetch('/delete' + filePath, { method: 'DELETE' })\n"+
		"            .then(response => {\n"+
		"                if (response.ok) {\n"+
		"                    alert('文件删除成功');\n"+
		"                    window.location.reload();\n"+
		"                } else {\n"+
		"                    return response.text().then(text => { throw new Error(text) });\n"+
		"                }\n"+
		"            })\n"+
		"            .catch(error => {\n"+
		"                alert('删除失败: ' + error.message);\n"+
		"            });\n"+
		"    }\n"+
		"}\n"+
		"</script>\n"+
		"</head>\n"+
		"<body>\n"+
		"<h1>Index of %s</h1>\n", html.EscapeString(name), html.EscapeString(name))

	// Add upload form - use a fixed upload endpoint and pass directory in URL
	currentPath := r.URL.Path
	if currentPath == "" {
		currentPath = "/"
	}
	// Clean the path and make sure it works with our upload handler
	uploadPath := strings.TrimPrefix(currentPath, "/")
	if uploadPath == "" {
		uploadPath = "/"
	} else {
		uploadPath = "/" + uploadPath
	}
	// Format the upload path correctly for the form
	encodedPath := strings.Trim(uploadPath, "/")

	fmt.Fprintf(w, "<div class=\"upload-form\">\n"+
		"<h3>Upload File</h3>\n"+
		"<form enctype=\"multipart/form-data\" action=\"/upload/%s\" method=\"post\">\n"+
		"<input type=\"file\" name=\"uploadfile\" required/>\n"+
		"<input type=\"submit\" value=\"Upload\" />\n"+
		"</form>\n"+
		"</div>\n", encodedPath)

	fmt.Fprintf(w, "<table>\n"+
		"<thead>\n"+
		"<tr>\n"+
		"<th>Name</th>\n"+
		"<th class=\"size\">Size</th>\n"+
		"<th>Type</th>\n"+
		"<th>Modified</th>\n"+
		"<th class=\"actions\">Actions</th>\n"+
		"</tr>\n"+
		"</thead>\n"+
		"<tbody>\n")

	// Add parent directory link if not at root
	if r.URL.Path != "/" && r.URL.Path != "" {
		parentDir := "../"
		fmt.Fprintf(w, "<tr><td><a class=\"directory\" href=\"%s\">%s</a></td><td class=\"size\">-</td><td>Directory</td><td>-</td><td class=\"actions\">-</td></tr>\n",
			parentDir, "..")
	}

	for _, d := range dirs {
		name := d.Name()
		url := html.EscapeString(name)
		escapedPath := html.EscapeString(r.URL.Path + url)

		if d.IsDir() {
			url += "/"
			fmt.Fprintf(w, "<tr><td><a class=\"directory\" href=\"%s\">%s/</a></td><td class=\"size\">-</td><td>Directory</td><td>%s</td><td class=\"actions\"><button class=\"delete-btn\" onclick=\"deleteFile('%s')\">删除</button></td></tr>\n",
				url, html.EscapeString(name), d.ModTime().Format("2006-01-02 15:04:05"), escapedPath)
		} else {
			humanSize := humanize.Bytes(uint64(d.Size()))
			fmt.Fprintf(w, "<tr><td><a class=\"file\" href=\"%s\">%s</a></td><td class=\"size\">%s</td><td>File</td><td>%s</td><td class=\"actions\"><button class=\"delete-btn\" onclick=\"deleteFile('%s')\">删除</button></td></tr>\n",
				url, html.EscapeString(name), humanSize, d.ModTime().Format("2006-01-02 15:04:05"), escapedPath)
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
		// 添加删除文件的处理
		http.HandleFunc("/delete/", func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "DELETE" {
				customHandler := &customHandler{root: http.Dir(fileOrDir)}
				customHandler.handleDelete(w, r)
			} else {
				http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			}
		})
		handler := customFileServer(http.Dir(fileOrDir))
		// 使用中间件处理
		http.Handle("/", customMdlwr(handler))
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
