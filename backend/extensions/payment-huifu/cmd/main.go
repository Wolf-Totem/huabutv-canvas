package main

import (
	huifu "huabutv/backend/extensions/payment-huifu"
	plugins "huabutv/backend/payment-plugins"
	"os"
)

func main() {
	if err := plugins.RunRPC(huifu.NewHuifuJspayProvider(nil), os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
