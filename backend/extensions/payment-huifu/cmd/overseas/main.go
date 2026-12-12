package main

import (
	"os"

	huifu "huabutv/backend/extensions/payment-huifu"
	plugins "huabutv/backend/payment-plugins"
)

func main() {
	if err := plugins.RunRPC(huifu.NewHuifuOverseasProvider(nil), os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
}
