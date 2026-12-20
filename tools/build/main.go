// SPDX-License-Identifier: GPL-2.0-only
package main

import (
	"flag"
	"fmt"
	"os"
	"ps4server/internal/releasebuild"
	"runtime"
)

func main() {
	goos := flag.String("os", runtime.GOOS, "target OS")
	arch := flag.String("arch", runtime.GOARCH, "target architecture")
	version := flag.String("version", "1.0.0", "server version")
	output := flag.String("out", "bin/ps4-server", "output executable")
	licenseOutput := flag.String("license-out", "", "optional 7-Zip license output")
	flag.Parse()
	license, err := releasebuild.Build(*goos, *arch, *version, *output)
	if err == nil && *licenseOutput != "" {
		err = os.WriteFile(*licenseOutput, license, 0644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
