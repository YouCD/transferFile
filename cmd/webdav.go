package cmd

import (
	"github.com/spf13/cobra"
)

var ()

func init() {

}

var webdavCmd = &cobra.Command{
	Use:   "webDAV",
	Short: "webDAV server",
	Run: func(_ *cobra.Command, _ []string) {

	},
}
