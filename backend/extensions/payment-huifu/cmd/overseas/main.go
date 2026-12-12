package main

import (
	"os"

	huifu "yingce/backend/extensions/payment-huifu"
	plugins "yingce/backend/payment-plugins"
)

func main() {
	if err := plugins.RunRPC(huifu.NewHuifuOverseasProvider(nil), os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
