package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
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
		handler := http.FileServer(http.Dir(fileOrDir))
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
