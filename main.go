package main

import (
	"flag"
	"os"
)

var (
	port      string
	fileOrDir string
	showVer   bool
	keep      bool
	sw        bool
	swDir     string

	shutdownFlag = false
)

func init() {
	flag.BoolVar(&showVer, "v", false, "show build version")
	flag.StringVar(&port, "p", "8000", "指定端口")
	flag.BoolVar(&keep, "k", false, "保持运行")
	flag.BoolVar(&sw, "sw", false, "软件安装")
	flag.StringVar(&swDir, "swDir", "", "软件存放位置")
	flag.Parse()
}
func main() {
	if showVer {
		ShowVersion()
		os.Exit(0)
	}

	if !sw {
		fileDownload()
		return
	}
	opsSW()
}
