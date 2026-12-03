package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

//nolint:gochecknoglobals // package-level variables set at build time via -ldflags
var (
	Version   string
	commitID  string
	buildTime string
	goVersion string
	buildUser string
)

//nolint:gochecknoglobals,forbidigo // cobra command registered in init()
var versionCmd = &cobra.Command{
	Use:     "version",
	Short:   "Print the version info of " + Name,
	Aliases: []string{"v"},
	Run: func(_ *cobra.Command, _ []string) {
		fmt.Printf("Version:   %s\n", Version)
		fmt.Printf("CommitID:  %s\n", commitID)
		fmt.Printf("BuildTime: %s\n", buildTime)
		fmt.Printf("GoVersion: %s\n", goVersion)
		fmt.Printf("BuildUser: %s\n", buildUser)
	},
}
