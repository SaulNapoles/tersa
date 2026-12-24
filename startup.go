package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Everything Claude Code loads before the first message is sent again with
// every request. startup adds up, from the transcript, which connector,
// plugin or file each part comes from. The transcript format is not
// documented, so whatever is missing or different is just not counted.
type startup struct {
	servers map[string]int    // MCP server key -> characters
	names   map[string]string // MCP server key -> name to show
	other   map[string]int
}

var (
	connectorNameRe = regexp.MustCompile(`This connector is named "([^"]{1,60})"`)
	notWordRe       = regexp.MustCompile(`[^A-Za-z0-9]+`)
)

func serverKey(name string) string { return strings.ToLower(notWordRe.ReplaceAllString(name, "_")) }

func (s *startup) add(raw json.RawMessage) {
	if s.servers == nil {
		s.servers, s.names, s.other = map[string]int{}, map[string]string{}, map[string]int{}
	}
	var a struct {
		Type        string   `json:"type"`
		AddedNames  []string `json:"addedNames"`
		AddedLines  []string `json:"addedLines"`
		AddedBlocks []string `json:"addedBlocks"`
		Files       []struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"files"`
	}
	if json.Unmarshal(raw, &a) != nil {
		return
	}
	switch a.Type {
	case "deferred_tools_delta": // the names of the tools that can be searched
		for _, l := range a.AddedLines {
			if p := strings.SplitN(l, "__", 3); len(p) == 3 && p[0] == "mcp" {
				key := serverKey(p[1])
				s.servers[key] += len(l) + 1
				if s.names[key] == "" {
					s.names[key] = p[1]
				}
			}
		}
	case "mcp_instructions_delta":
		for i, block := range a.AddedBlocks {
			if i >= len(a.AddedNames) {
				break
			}
			key := serverKey(a.AddedNames[i])
			s.servers[key] += len(block)
			s.names[key] = a.AddedNames[i]
			if m := connectorNameRe.FindStringSubmatch(block); m != nil {
				s.names[key] = m[1]
			}
		}
	case "skill_listing":
		var c struct {
			Content string `json:"content"`
		}
		_ = json.Unmarshal(raw, &c)
		s.other["skills"] += len(c.Content)
	case "instructions":
		for _, f := range a.Files {
			s.other["file "+filepath.Base(filepath.Dir(f.Path))+"/"+filepath.Base(f.Path)] += len(f.Content)
		}
	case "agent_listing_delta":
		for _, l := range a.AddedLines {
			s.other["agents"] += len(l)
		}
	}
}

func (s *startup) sizes() map[string]int {
	out := map[string]int{}
	for k, n := range s.servers {
		out["connector "+strings.TrimPrefix(s.names[k], "claude.ai ")] += n
	}
	for k, n := range s.other {
		if n > 0 {
			out[k] += n
		}
	}
	return out
}

// formatStart lists what fills the start of the sessions and what it costs.
func formatStart(r costReport) string {
	prefix := r.prefixSum / r.requests
	if prefix <= 45000 {
		return ""
	}
	type kv struct {
		k string
		v float64
	}
	type group struct {
		name  string
		total float64
		parts []kv
	}
	groups := map[string]*group{}
	sum := 0.0
	for k, v := range r.start {
		v /= float64(r.requests) // average tokens per request
		sum += v
		kind, name, _ := strings.Cut(k, " ")
		g := groups[kind]
		if g == nil {
			g = &group{name: kind}
			groups[kind] = g
		}
		g.total += v
		if name != "" {
			g.parts = append(g.parts, kv{name, v})
		}
	}
	var sorted []*group
	for _, g := range groups {
		sort.Slice(g.parts, func(i, j int) bool {
			if g.parts[i].v != g.parts[j].v {
				return g.parts[i].v > g.parts[j].v
			}
			return g.parts[i].k < g.parts[j].k
		})
		sorted = append(sorted, g)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].total > sorted[j].total })
	share := func(tokens float64) float64 { return 100 * tokens * rateRead * float64(r.requests) / r.total() }
	var b strings.Builder
	fmt.Fprintf(&b, "\nYour sessions start at %dk tokens; Claude Code alone starts at about 30k. All of it is read again with every\nrequest: %.0f%% of the total.", prefix/1000, share(float64(prefix)))
	if sum < 1000 {
		b.WriteString(" See what it is with /context and turn off what you don't use.\n")
		return b.String()
	}
	fmt.Fprintf(&b, " What can be turned off adds up to about %.0fk tokens:\n", sum/1000)
	where := map[string]string{
		"skills": "skills, by name and description (/plugin)", "agents": "agents, by name and description (/plugin)",
		"connector": "connectors (/mcp, or claude.ai settings)", "file": "CLAUDE.md and the files it imports",
	}
	for _, g := range sorted {
		fmt.Fprintf(&b, "  %5.1fk  %s", g.total/1000, where[g.name])
		for i, p := range g.parts {
			if i == 5 {
				fmt.Fprintf(&b, " and %d more", len(g.parts)-i)
				break
			}
			sep := ", "
			if i == 0 {
				sep = ": "
			}
			fmt.Fprintf(&b, "%s%s %.1fk", sep, p.k, p.v/1000)
		}
		b.WriteString("\n")
	}
	return b.String()
}
