// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Command contractdump prints the canonical contract dump of a modapi package
// directory by parsing Go source files directly.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"rimworld-go/pkg/internal/contractdump"
)

func main() {
	rootsFlag := flag.String("roots", "", "comma-separated root directories for rimworld-go/... package lookup")
	modapiDir := flag.String("modapi", "", "path to the modapi package directory")
	flag.Parse()
	if *rootsFlag == "" || *modapiDir == "" {
		fmt.Fprintln(os.Stderr, "usage: contractdump -roots r1,r2 -modapi dir")
		os.Exit(2)
	}
	var roots []string
	for _, r := range strings.Split(*rootsFlag, ",") {
		if r = strings.TrimSpace(r); r != "" {
			roots = append(roots, r)
		}
	}
	out, err := contractdump.Dump(roots, *modapiDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(out)
}
