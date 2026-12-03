package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/youcd/toolkit/log"

	"transferFile/pkg"
	"transferFile/pkg/config"
)

var (
	Name = "transferFile"

	webdavUser string
	webdavPass string
	webdavPort string

	// errFileOrDirRequired is returned when no file or directory argument is given.
	errFileOrDirRequired = errors.New("请指定文件或文件夹")
)

func init() {
	rootCmd.AddCommand(versionCmd, webdavCmd)

	rootCmd.PersistentFlags().StringVarP(&config.Port, "port", "p", "8000", "指定端口")
	rootCmd.PersistentFlags().BoolVarP(&config.Keep, "keep", "k", config.Keep, "保持运行")
	rootCmd.PersistentFlags().BoolVar(&config.Sw, "sw", config.Sw, "软件安装")
	rootCmd.PersistentFlags().StringVar(&config.SwDir, "swDir", "", "软件存放位置")

	rootCmd.PersistentFlags().StringVar(&webdavPort, "webdav.port", "", "指定WebDAV端口")
	rootCmd.PersistentFlags().StringVar(&webdavUser, "webdav.user", "admin", "WebDAV用户名")
	rootCmd.PersistentFlags().StringVar(&webdavPass, "webdav.pass", "password", "WebDAV密码")
}

var rootCmd = &cobra.Command{
	Use:  Name,
	Long: fmt.Sprintf("%s is a tool for transferring files and folders between devices over a network.", Name),
	Args: func(cmd *cobra.Command, args []string) error {
		// 如果使用 --sw 标志,则不需要位置参数
		sw, _ := cmd.Flags().GetBool("sw")
		if sw {
			return nil
		}
		if len(args) == 0 {
			return errFileOrDirRequired
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		ctx := cmd.Context()
		ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer func() {
			log.WithCtx(ctx).Info("shutting down server")
			stop()
		}()

		// 如果使用 --sw 标志,则使用 SwDir;否则使用位置参数
		if config.Sw {
			if config.SwDir == "" {
				log.WithCtx(ctx).Error("请指定软件存放位置(--swDir)")
				return
			}
			config.FileOrDir = config.SwDir
		} else {
			if len(args) == 0 {
				log.WithCtx(ctx).Error("请指定文件或文件夹")
				return
			}
			fileOrDir := args[0]
			config.FileOrDir = fileOrDir
		}

		// 启动文件服务
		go pkg.FileDownload(ctx)

		if webdavPort != "" {
			if pkg.IsDir(config.FileOrDir) {
				err := pkg.StartWebDavServer(config.FileOrDir, webdavUser, webdavPass, webdavPort)
				if err != nil {
					log.WithCtx(ctx).Error(err)
				}
			} else {
				log.WithCtx(ctx).Warn("请指定文件夹")
			}
		}

		// 轮询 ShutdownFlag, 文件下载完成后自动退出
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if config.ShutdownFlag {
					stop()
				}
			}
		}
	},
}

func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		log.WithCtx(rootCmd.Context()).Error(err)
		os.Exit(1)
	}
}
