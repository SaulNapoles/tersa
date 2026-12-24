package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, dir, name, body string) string {
	p := filepath.Join(dir, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOutlineLanguages(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]struct{ body, want string }{
		"a.ts":    {"import x from 'y'\nexport async function load(id: string) {\n}\nexport const save = async (x) => {\n}\nexport interface User {\n}\nclass Repo {\n  async find(id: number): Promise<User> {\n  }\n}\n", "2: export async function load|4: export const save|6: export interface User|8: class Repo|9:   async find"},
		"a.py":    {"import os\n\nclass Cart:\n    def total(self):\n        pass\n\nasync def main():\n    pass\n", "3: class Cart:|4:     def total(self):|7: async def main():"},
		"a.swift": {"import SwiftUI\nstruct ContentView: View {\n    var body: some View { Text(\"x\") }\n    private func load() async {\n    }\n}\n", "2: struct ContentView: View|4:     private func load() async"},
		"a.md":    {"# Title\ntext\n## Install\n", "1: # Title|3: ## Install"},
	}
	for name, c := range cases {
		p := writeFile(t, dir, name, c.body)
		out, err := Outline(p, 4000, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range strings.Split(c.want, "|") {
			if !strings.Contains(out, w) {
				t.Errorf("%s: missing %q in\n%s", name, w, out)
			}
		}
	}
}

func TestOutlineDirSkipsNoise(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "src/app.ts", "x")
	writeFile(t, dir, "node_modules/big/index.js", "x")
	writeFile(t, dir, "README.md", "x")
	out, err := Outline(dir, 4000, 3)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "src/ (1 file)") || !strings.Contains(out, "node_modules/ (skipped)") || strings.Contains(out, "index.js") || !strings.Contains(out, "README.md") {
		t.Fatalf("got:\n%s", out)
	}
}
