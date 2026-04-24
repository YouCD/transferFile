package cmd

import (
	"github.com/spf13/cobra"
)

func init() {
}

var webdavCmd = &cobra.Command{
	Use:   "webDAV",
	Short: "webDAV server",
	Run: func(_ *cobra.Command, _ []string) {
	},
}
