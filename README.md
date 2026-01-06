# 📁 transferFile - 文件传输服务器

这个Go程序提供了一个带有上传和删除功能的HTTP文件服务器，用于方便地传输文件。

## ✨ 功能

- 📂 文件浏览：使用浏览器访问根路径(/)来浏览目录和文件
- 📤 文件上传：通过POST请求到/upload端点上传文件
- 🗑️ 文件删除：通过DELETE请求到/delete端点删除文件
- 🔒 安全防护：内置路径遍历防护，防止访问目录外的文件

## 🚀 使用方法

### 编译

```bash
go build -o transferFile .
```

### 运行服务器

```bash
./transferFile
```

服务器将在端口8080上启动。

### 上传文件

使用以下方式上传文件：

1. 通过HTML表单：
   ```html
   <form enctype="multipart/form-data" action="/upload" method="post">
     <input type="file" name="uploadfile" />
     <input type="submit" value="Upload" />
   </form>
   ```

2. 使用curl命令：
   ```bash
   curl -X POST -F "uploadfile=@/path/to/your/file" http://localhost:8080/upload
   ```

### 删除文件

使用DELETE请求删除文件：

```bash
curl -X DELETE "http://localhost:8080/delete?file=filename.txt"
```

## ⚙️ 配置

你可以在main函数中修改`fileOrDir`变量来指定服务器提供服务的目录。

## 🛡️ 安全注意事项

- 服务器包含路径遍历防护，防止访问目录外的文件
- 上传文件大小限制为10MB
- 只能删除指定目录中的文件