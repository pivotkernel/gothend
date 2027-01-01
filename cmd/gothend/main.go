package main

import (
	"fmt"
	"os"

	"github.com/pivotkernel/gothend/internal/scaffold"
)

func main() {
	if err := scaffold.Run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "gothend:", err)
		os.Exit(1)
	}
}
