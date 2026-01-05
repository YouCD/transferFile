package main

import (
	"fmt"
	"net/http"
	"os"
)

func opsSW() {
	server := NewServer()
	if !Exists(swDir) {
		fmt.Printf("%s目录不存在\n", swDir)
		os.Exit(-1)
	}
	http.Handle("/", http.StripPrefix("/", http.FileServer(&Fs{
		Dir: swDir,
	})))
	if err := server.ListenAndServe(); err != nil {
		fmt.Println(err)
		os.Exit(-1)
	}

}
