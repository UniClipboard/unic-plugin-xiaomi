package main

import (
	"os"

	xiaomi "github.com/UniClipboard/unic-plugin-xiaomi"
	"github.com/uniclipboard/unic/plugin"
)

func main() {
	if err := plugin.Serve(xiaomi.New()); err != nil {
		os.Exit(1)
	}
}
