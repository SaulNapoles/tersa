// Command replay stands in for npm, go, git, pytest… in the comparison with
// fastsh: called with one of the command lines of bench/manifest.json, it
// prints the output recorded for it and exits with the recorded code. See
// bench/fastsh.py.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	name := strings.TrimSuffix(filepath.Base(strings.ReplaceAll(os.Args[0], `\`, "/")), ".exe")
	line := strings.Join(append([]string{name}, os.Args[1:]...), " ")
	if name == "replay" { // replay FILE, for commands that fastsh has built in
		line = strings.Join(os.Args[1:], " ")
	}
	dir := os.Getenv("REPLAY_CORPUS")
	data, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Clean(dir)), "manifest.json"))
	var list []struct {
		File, Cmd string
		Exit      int
	}
	if err == nil {
		err = json.Unmarshal(data, &list)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "replay:", err)
		os.Exit(98)
	}
	for _, e := range list {
		if e.File == line || strings.ReplaceAll(e.Cmd, "'", "") == line {
			out, err := os.ReadFile(filepath.Join(dir, e.File))
			if err != nil {
				fmt.Fprintln(os.Stderr, "replay:", err)
				os.Exit(98)
			}
			os.Stdout.Write(out)
			os.Exit(e.Exit)
		}
	}
	fmt.Fprintln(os.Stderr, "replay: no recorded output for:", line)
	os.Exit(99)
}
