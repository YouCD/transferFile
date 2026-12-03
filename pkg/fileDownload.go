package pkg

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/youcd/toolkit/log"

	"transferFile/pkg/config"

	"github.com/dustin/go-humanize"
)

// fileHandler
//
//	@Description: 单独文件的 handler
//	@param writer
//	@param request
func fileHandler(writer http.ResponseWriter, request *http.Request) {
	http.ServeFile(writer, request, config.FileOrDir)
}

// getWgetCMD
//
//	@Description: 生成 wget 命令
func getWgetCMD() {
	ip := GetIP()
	switch {
	case IsDir(config.FileOrDir):
		if !strings.HasSuffix(config.FileOrDir, "/") {
			config.FileOrDir += "/"
		}
		err := filepath.Walk(config.FileOrDir,
			func(path string, _ os.FileInfo, err error) error {
				if err != nil {
					return err
				}
				if !IsDir(path) {
					fmt.Printf("wget http://%s:%s/%s\n", ip, config.Port, strings.ReplaceAll(path, config.FileOrDir, ""))
				}
				return nil
			})
		if err != nil {
			log.WithCtx(context.Background()).Error(err)
		}
	case !IsDir(config.FileOrDir):
		base := path.Base(config.FileOrDir)
		fmt.Printf("wget http://%s:%s/%s\n", ip, config.Port, base)
	}
}

// mdlwr
//
//	@Description: 文件或文件夹的中间件
//	@param h
//	@return http.Handler
func mdlwr(h http.Handler) http.Handler {
	switch {
	case IsDir(config.FileOrDir):
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			h.ServeHTTP(w, r)
			if !config.Keep {
				config.ShutdownFlag = true
			}
		})

	case !IsDir(config.FileOrDir):
		base := path.Base(config.FileOrDir)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment;filename="+base)
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0, post-check=0, pre-check=0")
			h.ServeHTTP(w, r)
			if !config.Keep {
				config.ShutdownFlag = true
			}
		})
	}

	return nil
}

// customMdlwr wraps the handler but excludes upload paths from the content-type override
func customMdlwr(h http.Handler) http.Handler {
	switch {
	case IsDir(config.FileOrDir):
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// For upload requests, don't set the download headers
			if strings.HasPrefix(r.URL.Path, "/upload") {
				// Don't set content-type headers for upload requests
				h.ServeHTTP(w, r)
			} else {
				// For regular file/directory requests, set the download headers
				w.Header().Set("Content-Type", "application/octet-stream")
				h.ServeHTTP(w, r)
				if !config.Keep {
					config.ShutdownFlag = true
				}
			}
		})

	case !IsDir(config.FileOrDir):
		base := path.Base(config.FileOrDir)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", "attachment;filename="+base)
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0, post-check=0, pre-check=0")
			h.ServeHTTP(w, r)
			if !config.Keep {
				config.ShutdownFlag = true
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
	if r.Method == http.MethodDelete {
		h.handleDelete(w, r)
		return
	}
	// Handle file upload
	if r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/upload") {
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
	if r.Method != http.MethodDelete {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Get the file path from URL
	filePath := strings.TrimPrefix(r.URL.Path, "/delete/")
	if filePath == "" {
		http.Error(w, "File path not specified", http.StatusBadRequest)
		return
	}
	// Reject traversal segments so the path can never escape the root
	if strings.Contains(filePath, "..") {
		http.Error(w, "Invalid file path", http.StatusBadRequest)
		return
	}

	// Convert to file system path
	fsPath := filepath.Join(config.FileOrDir, filePath)

	// Check if file exists
	//nolint:gosec // G703 false positive: filePath is root-relative and ".." is rejected above
	if _, err := os.Stat(fsPath); os.IsNotExist(err) {
		http.Error(w, "File does not exist", http.StatusNotFound)
		return
	}

	// Remove the file or directory
	//nolint:gosec // G703 false positive: filePath is root-relative and ".." is rejected above
	if err := os.RemoveAll(fsPath); err != nil {
		http.Error(w, "Unable to delete file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Send success response
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprintf(w, "File %s deleted successfully", html.EscapeString(filePath))
}

// handleUpload handles file upload requests
func (h *customHandler) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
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
	defer func() {
		if err := file.Close(); err != nil {
			log.WithCtx(r.Context()).Errorf("failed to close uploaded file: %v", err)
		}
	}()

	// Get the target directory from URL path
	relPath, ok := strings.CutPrefix(r.URL.Path, "/upload/")
	if !ok {
		relPath = ""
	}
	// Reject traversal segments so the path can never escape the root
	if strings.Contains(relPath, "..") {
		http.Error(w, "Invalid upload path", http.StatusBadRequest)
		return
	}

	// Convert to file system path
	uploadDir := filepath.Join(config.FileOrDir, relPath)

	// Create the target file (path.Base strips any directory components from the client-supplied filename)
	targetPath := filepath.Join(uploadDir, path.Base(handler.Filename))

	// Ensure the target directory exists
	//nolint:gosec // G703 false positive: relPath is root-relative and ".." is rejected above
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		http.Error(w, "Unable to create directory: "+err.Error(), http.StatusInternalServerError)
		return
	}

	dst, err := os.Create(targetPath)
	if err != nil {
		http.Error(w, "Unable to create file: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer func() {
		if err := dst.Close(); err != nil {
			log.WithCtx(r.Context()).Errorf("failed to close uploaded file: %v", err)
		}
	}()

	// Copy the uploaded file to the target
	_, err = io.Copy(dst, file)
	if err != nil {
		http.Error(w, "Error saving file: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Redirect back to the directory (always a relative path under the server root)
	w.Header().Set("Location", "/"+relPath)
	w.WriteHeader(http.StatusSeeOther)
}

// serveFile serves the file or directory at the given path
func serveFile(w http.ResponseWriter, r *http.Request, fs http.FileSystem, name string) {
	f, err := fs.Open(name)
	if err != nil {
		msg, code := toHTTPError(err)
		http.Error(w, msg, code)
		return
	}
	defer func() {
		if err := f.Close(); err != nil {
			log.WithCtx(r.Context()).Errorf("failed to close file: %v", err)
		}
	}()

	d, err := f.Stat()
	if err != nil {
		msg, code := toHTTPError(err)
		http.Error(w, msg, code)
		return
	}

	if d.IsDir() {
		// Try to redirect if the directory name doesn't end in a slash
		if !strings.HasSuffix(r.URL.Path, "/") {
			// r.URL.Path is always a relative server path, safe to redirect to
			w.Header().Set("Location", r.URL.Path+"/")
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}

		// Serve directory index
		serveDirectory(w, r, f, name)
		return
	}

	// Check if this is an install.sh file that needs template rendering
	if strings.HasSuffix(name, "install.sh") {
		serveTemplateFile(w, r, fs, name, d)
		return
	}

	// Serve the file
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		http.Error(w, "File is not seekable", http.StatusInternalServerError)
		return
	}
	http.ServeContent(w, r, d.Name(), d.ModTime(), rs)
}

// DirEntry represents a directory entry for the template
type DirEntry struct {
	Name     string
	URL      string
	Size     string
	Type     string
	Modified string
	IsDir    bool
	Path     string
}

// PageData represents the data for the directory page template
type PageData struct {
	Title       string
	CurrentPath string
	Entries     []DirEntry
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

	// Prepare data for the template
	var entries []DirEntry

	// Add parent directory link if not at root
	if r.URL.Path != "/" && r.URL.Path != "" {
		entries = append(entries, DirEntry{
			Name:     "..",
			URL:      "../",
			Size:     "-",
			Type:     "Directory",
			Modified: "-",
			IsDir:    true,
			Path:     r.URL.Path + "..",
		})
	}

	for _, d := range dirs {
		name := d.Name()
		url := name
		if d.IsDir() {
			url += "/"
		}

		entry := DirEntry{
			Name:  name,
			URL:   url,
			Type:  "File",
			IsDir: d.IsDir(),
			Path:  r.URL.Path + url,
		}

		if d.IsDir() {
			entry.Type = "Directory"
			entry.Size = "-"
			entry.Modified = d.ModTime().Format("2006-01-02 15:04:05")
		} else {
			size := d.Size()
			if size < 0 {
				entry.Size = "0 B"
			} else {
				entry.Size = humanize.Bytes(uint64(size))
			}
			entry.Modified = d.ModTime().Format("2006-01-02 15:04:05")
		}

		entries = append(entries, entry)
	}

	data := PageData{
		Title:       "Index of " + name,
		CurrentPath: r.URL.Path,
		Entries:     entries,
	}

	// Define the HTML template
	tmpl := `
<!DOCTYPE html>
<html>
<head>
	<meta name="viewport" content="width=device-width, initial-scale=1.0" />
	<title>{{.Title}}</title>
	<style>
		body { font-family: Arial, sans-serif; margin: 40px; }
		.directory { font-weight: bold; color: #0066cc; }
		.file { color: #333; }
		td.size, th.size { text-align: center; }
		td.actions, th.actions { text-align: center; }
		table { width: 100%; border-collapse: collapse; }
		th, td { padding: 8px; text-align: left; border-bottom: 1px solid #ddd; }
		.upload-form { margin: 20px 0; padding: 20px; border: 1px solid #eee; background-color: #f9f9f9; }
		.upload-form input[type="file"] { margin-right: 10px; }
		.upload-form input[type="submit"] { padding: 5px 15px; }
		.delete-btn { background-color: #ff4444; color: white; border: none; padding: 4px 8px; text-decoration: none; cursor: pointer; border-radius: 3px; font-size: 12px; }
		.delete-btn:hover { background-color: #cc0000; }
		.progress-container { margin-top: 10px; display: none; }
		.progress-bar { width: 100%; height: 20px; background-color: #f0f0f0; border-radius: 10px; overflow: hidden; }
		.progress-fill { height: 100%; width: 0%; background-color: #4CAF50; transition: width 0.3s ease; }
		.progress-text { text-align: center; margin-top: 5px; font-weight: bold; }
		.table-wrap { overflow-x: auto; -webkit-overflow-scrolling: touch; }
		table { min-width: 480px; }
		@media (max-width: 640px) {
			body { margin: 10px; }
			h1 { font-size: 1.4em; }
			.hide-mobile { display: none; }
			table { min-width: 0; }
			th, td { padding: 6px 4px; }
			.upload-form { margin: 10px 0; padding: 10px; }
			.upload-form h3 { font-size: 1em; margin-bottom: 8px; }
			.upload-form input[type="file"] { font-size: 16px; width: 100%; box-sizing: border-box; }
			.delete-btn { padding: 8px 12px; font-size: 14px; }
		}
	</style>
	<script>
		function deleteFile(filePath) {
			if (confirm('确定要删除 "' + filePath + '" 吗？此操作不可撤销！')) {
				fetch('/delete' + filePath, { method: 'DELETE' })
					.then(response => {
						if (response.ok) {
							window.location.reload();
						} else {
							return response.text().then(text => { throw new Error(text) });
						}
					})
					.catch(error => {
						alert('删除失败: ' + error.message);
					});
			}
		}
		
		function uploadFileWithProgress(formElement) {
			const fileInput = formElement.querySelector('input[type="file"]');
			const file = fileInput.files[0];
			
			if (!file) {
				alert('请选择一个文件');
				return;
			}
			
			// 创建进度显示元素
			let progressContainer = document.getElementById('progress-container');
			if (!progressContainer) {
				document.querySelector('.upload-form').insertAdjacentHTML('beforeend', 
					'<div id="progress-container" class="progress-container">' +
						'<div id="progress-bar" class="progress-bar">' +
							'<div id="progress-fill" class="progress-fill"></div>' +
						'</div>' +
						'<div id="progress-text" class="progress-text">0%</div>' +
					'</div>');
				progressContainer = document.getElementById('progress-container');
			}
			
			progressContainer.style.display = 'block';
			document.getElementById('progress-fill').style.width = '0%';
			document.getElementById('progress-text').textContent = '0%';
			
			const formData = new FormData(formElement);
			
			const xhr = new XMLHttpRequest();
			
			xhr.upload.addEventListener('progress', function(e) {
				if (e.lengthComputable) {
					const percentComplete = Math.round((e.loaded / e.total) * 100);
					document.getElementById('progress-fill').style.width = percentComplete + '%';
					document.getElementById('progress-text').textContent = percentComplete + '%';
				}
			});
			
			xhr.addEventListener('load', function() {
				if (xhr.status === 200 || xhr.status === 303) {
					// 上传成功，刷新页面
					window.location.reload();
				} else {
					// 上传失败
					alert('上传失败: ' + xhr.responseText);
					progressContainer.style.display = 'none';
				}
			});
			
			xhr.addEventListener('error', function() {
				alert('上传出错');
				progressContainer.style.display = 'none';
			});
			
			xhr.open('POST', formElement.action);
			xhr.send(formData);
			
			// 阻止默认提交
			return false;
		}
		
		// 添加自动上传功能
		function autoUploadFile(inputElement) {
			const formElement = inputElement.form;
			if (inputElement.files.length > 0) {
				uploadFileWithProgress(formElement);
			}
		}
	</script>
</head>
<body>
	<h1>{{.Title}}</h1>
	
	<div class="upload-form">
		<h3>Upload File</h3>
		<form id="uploadForm" enctype="multipart/form-data" action="/upload{{.CurrentPath}}" method="post">
			<input type="file" name="uploadfile" required onchange="autoUploadFile(this)" />
		</form>
	</div>
	
	<div class="table-wrap">
	<table>
		<thead>
			<tr>
				<th>Name</th>
				<th class="size">Size</th>
				<th class="hide-mobile">Type</th>
				<th class="hide-mobile">Modified</th>
				<th class="actions">Actions</th>
			</tr>
		</thead>
		<tbody>
			{{range .Entries}}
			<tr>
				<td>
					{{if .IsDir}}
						<a class="directory" href="{{.URL}}">{{.Name}}/</a>
					{{else}}
						<a class="file" href="{{.URL}}">{{.Name}}</a>
					{{end}}
				</td>
				<td class="size">{{.Size}}</td>
				<td class="hide-mobile">{{.Type}}</td>
				<td class="hide-mobile">{{.Modified}}</td>
				<td class="actions">
					{{if ne .Name ".."}}
						<button class="delete-btn" onclick="deleteFile('{{.Path}}')">删除</button>
					{{else}}
						-
					{{end}}
				</td>
			</tr>
			{{end}}
		</tbody>
	</table>
	</div>
	<hr>
	<address>File Server</address>
</body>
</html>`

	// Parse and execute the template
	t, err := template.New("directory").Parse(tmpl)
	if err != nil {
		http.Error(w, "Template parsing error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := t.Execute(w, data); err != nil {
		log.WithCtx(r.Context()).Errorf("Template execution error: %v", err)
	}
}

// serveTemplateFile serves a template file with variable substitution
func serveTemplateFile(w http.ResponseWriter, r *http.Request, fs http.FileSystem, name string, d os.FileInfo) {
	// Read the file content
	f, err := fs.Open(name)
	if err != nil {
		http.Error(w, "Failed to open file", http.StatusInternalServerError)
		return
	}
	defer func() { _ = f.Close() }()

	content, err := io.ReadAll(f)
	if err != nil {
		http.Error(w, "Failed to read file", http.StatusInternalServerError)
		return
	}

	// Parse and execute the template
	tmpl, err := template.New(d.Name()).Parse(string(content))
	if err != nil {
		http.Error(w, "Template parsing error: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Prepare template data
	data := map[string]string{
		"IP":   GetIP(),
		"Port": config.Port,
	}

	// Execute template and write to response
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment;filename="+d.Name())
	if err := tmpl.Execute(w, data); err != nil {
		log.WithCtx(r.Context()).Errorf("Template execution error: %v", err)
		http.Error(w, "Template execution error", http.StatusInternalServerError)
		return
	}
}

// toHTTPError returns the HTTP error code corresponding to the given error
func toHTTPError(err error) (string, int) {
	if os.IsNotExist(err) {
		return "404 Not Found", http.StatusNotFound
	}
	if os.IsPermission(err) {
		return "403 Forbidden", http.StatusForbidden
	}
	return "500 Internal Server Error", http.StatusInternalServerError
}

func FileDownload(ctx context.Context) {
	server := NewServer()

	go func() {
		switch {
		case IsDir(config.FileOrDir):
			// 如果是文件夹默认为 持续运行 不关闭 服务
			config.Keep = true
			// 添加删除文件的处理
			http.HandleFunc("/delete/", func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodDelete {
					customHandler := &customHandler{root: http.Dir(config.FileOrDir)}
					customHandler.handleDelete(w, r)
				} else {
					http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
				}
			})
			handler := customFileServer(http.Dir(config.FileOrDir))
			// 使用中间件处理
			http.Handle("/", customMdlwr(handler))
		case !IsDir(config.FileOrDir):
			stat, err := os.Stat(config.FileOrDir)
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
		log.WithCtx(ctx).Infof("listen on http://0.0.0.0:%s", config.Port)
		// 生成wget命令
		getWgetCMD()
		if err := server.ListenAndServe(); err != nil {
			fmt.Println(err)
			os.Exit(-1)
		}
	}()

	for range ctx.Done() {
		_ = server.Shutdown(ctx)
		return
	}
}
