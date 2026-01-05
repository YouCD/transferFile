package main

import "fmt"

var (
	Version   string
	commitID  string
	buildTime string
	goVersion string
	buildUser string
)

func ShowVersion() {
	fmt.Printf("Version:   %s\n", Version)
	fmt.Printf("CommitID:  %s\n", commitID)
	fmt.Printf("BuildTime: %s\n", buildTime)
	fmt.Printf("GoVersion: %s\n", goVersion)
	fmt.Printf("BuildUser: %s\n", buildUser)
}
