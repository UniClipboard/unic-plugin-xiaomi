package main

import (
	"os"

	starter "github.com/UniClipboard/unic-plugin-template/go"
	"github.com/uniclipboard/unic/plugin"
)

func main() {
	if err := plugin.Serve(starter.New()); err != nil {
		os.Exit(1)
	}
}
