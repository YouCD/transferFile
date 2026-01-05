package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/gorilla/handlers"
)

// GetIP
//
//	@Description: 格式IP地址为支付传
//	@return ip
func GetIP() (ip string) {
	ipByte, err := externalIP()
	if err != nil {
		return "0.0.0.0"
	}
	return ipByte.String()
}

// externalIP
//
//	@Description: 获取出口网卡的IP
//	@return net.IP
//	@return error
func externalIP() (net.IP, error) {
	conn, err := net.Dial("udp", "8.9.10.11:2342")
	if err != nil {
		fmt.Println("Error", err)
	}
	localaddr := conn.LocalAddr()
	addr, _ := net.ResolveUDPAddr("udp", localaddr.String())

	ip := net.ParseIP(addr.IP.String())
	if ip.To4() != nil {
		return ip, nil
	}
	return nil, errors.New("connected to the network?")
}

// Exists 判断所给路径文件/文件夹是否存在
func Exists(path string) bool {
	_, err := os.Stat(path) //os.Stat获取文件信息
	if err != nil {
		if os.IsExist(err) {
			return true
		}
		return false
	}
	return true
}

// IsDir 判断所给路径是否为文件夹
func IsDir(path string) bool {
	if !Exists(path) {
		return false
	}
	s, err := os.Stat(path)
	if err != nil {
		return false
	}
	return s.IsDir()
}

func NewServer() *http.Server {
	return &http.Server{
		Addr:        GetIP() + ":" + port,
		IdleTimeout: 5 * time.Second, // 设置IdleTimeout
		Handler:     handlers.LoggingHandler(os.Stdout, http.DefaultServeMux),
	}
}
