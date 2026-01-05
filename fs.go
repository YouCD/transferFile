package main

import (
	"bytes"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"text/template"
)

type Fs struct {
	Dir string
}

func (f *Fs) Open(name string) (http.File, error) {
	path := path.Clean("/" + name)[1:]
	if path == "" {
		path = "."
	}
	path, err := filepath.Localize(path)
	if err != nil {
		return nil, errors.New("http: invalid or unsafe file path")
	}
	dir := f.Dir
	if dir == "" {
		dir = "."
	}

	fullName := filepath.Join(dir, path)
	if strings.HasSuffix(fullName, "install.sh") {
		content, err := f.Rendering(fullName)
		if err != nil {
			log.Print("error:", err)
			return nil, err
		}
		temp, err := os.CreateTemp("", "install.sh")
		if err != nil {
			log.Print("error:", err)
			return nil, err
		}
		_, err = temp.Write(content)
		if err != nil {
			log.Print("error:", err)
			return nil, err
		}
		return temp, nil
	}

	file, err := os.Open(fullName)
	if err != nil {
		return nil, mapOpenError(err, fullName, filepath.Separator, os.Stat)
	}

	return file, nil
}
func mapOpenError(originalErr error, name string, sep rune, stat func(string) (fs.FileInfo, error)) error {
	if errors.Is(originalErr, fs.ErrNotExist) || errors.Is(originalErr, fs.ErrPermission) {
		return originalErr
	}

	parts := strings.Split(name, string(sep))
	for i := range parts {
		if parts[i] == "" {
			continue
		}
		fi, err := stat(strings.Join(parts[:i+1], string(sep)))
		if err != nil {
			return originalErr
		}
		if !fi.IsDir() {
			return fs.ErrNotExist
		}
	}
	return originalErr
}

func (f *Fs) Rendering(fullName string) (content []byte, err error) {
	t := template.New("install.sh")
	files, err := t.ParseFiles(fullName)
	if err != nil {
		log.Print("error:", err)
		return nil, err
	}
	var c bytes.Buffer
	dataMap := map[string]string{
		"IP":   GetIP(),
		"Port": port,
	}

	if err = files.Execute(&c, dataMap); err != nil {
		log.Print("error:", err)
		return nil, err
	}
	return c.Bytes(), nil
}
