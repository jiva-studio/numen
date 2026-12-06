// Command gosource prints, as one JSON object, what the syntax tree of each Go file shows, for the
// files named on standard input one path per line: {"<file>": {"tests": 1, "calls": [...],
// "urls": [...], "addresses": [...]}}. See fileFacts for the fields.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	auditMode := flag.Bool("audit", false, "report security audit signals for non-test Go files")
	flag.Parse()

	if *auditMode {
		runAudit(flag.Args())
		return
	}

	found := map[string]fileFacts{}
	for _, path := range readStdinPaths() {
		src, err := os.ReadFile(path)
		if err != nil {
			fail(err)
		}
		found[path] = readSource(path, src)
	}
	if err := json.NewEncoder(os.Stdout).Encode(found); err != nil {
		fail(err)
	}
}

func runAudit(args []string) {
	var paths []string
	if len(args) > 0 {
		var err error
		paths, err = listAuditGoFiles(args)
		if err != nil {
			fail(err)
		}
	} else {
		paths = readStdinPaths()
	}

	found := map[string]fileAudit{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			fail(err)
		}
		found[path] = readAudit(path, src)
	}
	if err := json.NewEncoder(os.Stdout).Encode(found); err != nil {
		fail(err)
	}
}

func readStdinPaths() []string {
	var paths []string
	lines := bufio.NewScanner(os.Stdin)
	for lines.Scan() {
		path := strings.TrimSpace(lines.Text())
		if path != "" {
			paths = append(paths, path)
		}
	}
	if err := lines.Err(); err != nil {
		fail(err)
	}
	return paths
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
