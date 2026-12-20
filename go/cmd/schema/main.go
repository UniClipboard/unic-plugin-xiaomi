package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"

	starter "github.com/UniClipboard/unic-plugin-template/go"
	"github.com/uniclipboard/unic/plugin/settings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: schema <output-path>...")
		os.Exit(2)
	}
	raw, err := settings.Generate[starter.Config]()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data := append(raw, '\n')
	for _, out := range os.Args[1:] {
		if err := os.WriteFile(out, data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	sum := sha256.Sum256(data)
	fmt.Println(hex.EncodeToString(sum[:]))
}
