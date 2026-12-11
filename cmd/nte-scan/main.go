package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"nte-optimizer/internal/buildinfo"
	"nte-optimizer/internal/scanner"
)

func main() {
	var options scanner.Options
	bindScannerFlags(flag.CommandLine, &options)
	version := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *version {
		fmt.Println(buildinfo.String())
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	err := scanner.Run(ctx, options, os.Stdout, os.Stderr)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
