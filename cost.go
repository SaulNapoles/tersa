package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Costs are in input-token equivalents, with Anthropic's price ratios. They
// are the same for every model, so shares don't depend on which one was used.
const (
	rateRead    = 0.1
	rateWrite5m = 1.25
	rateWrite1h = 2.0
	rateOutput  = 5.0
)

type tokenUse struct {
	Input  int `json:"input_tokens"`
	Write  int `json:"cache_creation_input_tokens"`
	Read   int `json:"cache_read_input_tokens"`
	Output int `json:"output_tokens"`
	Detail struct {
		H1 int `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

func (u tokenUse) context() int { return u.Input + u.Write + u.Read }
func (u tokenUse) writeCost() float64 {
	return rateWrite1h*float64(u.Detail.H1) + rateWrite5m*float64(u.Write-u.Detail.H1)
}
func (u tokenUse) writeRate() float64 {
	if u.Detail.H1 > 0 {
		return rateWrite1h
	}
	return rateWrite5m
}

type request struct {
	id string
	u  tokenUse
	// counted is false for requests that another transcript already has:
	// resumed and forked sessions copy the history they start from.
	counted bool
}

type toolResult struct {
	tool  string
	chars int
	at    int // requests made before it
}

type session struct {
	reqs    []request
	results []toolResult
	start   map[string]int // characters loaded before the first request, by source
}

// readSession reads one transcript. seen holds the ids of requests and tool
// calls found in earlier transcripts.
func readSession(r io.Reader, seen map[string]bool) session {
	var s session
	index := map[string]int{}
	tools := map[string]string{}
	var loaded startup
	rd := bufio.NewReaderSize(r, 1<<20)
	for {
		line, err := rd.ReadBytes('\n')
		var d struct {
			Type    string `json:"type"`
			Message struct {
				ID      string          `json:"id"`
				Model   string          `json:"model"`
				Usage   *tokenUse       `json:"usage"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
			Attachment json.RawMessage `json:"attachment"`
		}
		if json.Unmarshal(line, &d) == nil {
			m := d.Message
			if d.Type == "attachment" && len(s.reqs) == 0 {
				loaded.add(d.Attachment)
			}
			if d.Type == "assistant" && m.Usage != nil && m.ID != "" && m.Model != "<synthetic>" {
				if i, ok := index[m.ID]; ok {
					s.reqs[i].u = *m.Usage // one request spans several lines; the last is complete
				} else {
					index[m.ID] = len(s.reqs)
					s.reqs = append(s.reqs, request{id: m.ID, u: *m.Usage, counted: !seen[m.ID]})
				}
			}
			var blocks []struct {
				Type      string          `json:"type"`
				ID        string          `json:"id"`
				Name      string          `json:"name"`
				ToolUseID string          `json:"tool_use_id"`
				Content   json.RawMessage `json:"content"`
			}
			if json.Unmarshal(m.Content, &blocks) == nil {
				for _, b := range blocks {
					switch b.Type {
					case "tool_use":
						tools[b.ID] = b.Name
					case "tool_result":
						if name := tools[b.ToolUseID]; name != "" && !seen[b.ToolUseID] {
							seen[b.ToolUseID] = true
							s.results = append(s.results, toolResult{toolGroup(name), textLen(b.Content), len(s.reqs)})
						}
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	for _, q := range s.reqs {
		seen[q.id] = true
	}
	s.start = loaded.sizes()
	return s
}

func toolGroup(name string) string {
	if p := strings.Split(name, "__"); len(p) >= 3 && p[0] == "mcp" {
		return "MCP " + p[1]
	}
	return name
}

func textLen(raw json.RawMessage) int {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return len(s)
	}
	var parts []struct {
		Text string `json:"text"`
	}
	n := 0
	if json.Unmarshal(raw, &parts) == nil {
		for _, p := range parts {
			n += len(p.Text)
		}
	}
	return n
}

type costReport struct {
	sessions, requests              int
	read, write, rewrite, out, in   float64
	contextSum, prefixSum, compacts int
	tools                           map[string]float64
	start                           map[string]float64 // tokens at the start, summed over requests
	all                             []session
}

func (r costReport) total() float64 { return r.read + r.write + r.out + r.in }

// isRewrite: most of the context had to be written to the cache again, as
// happens after a break longer than the cache lifetime.
func isRewrite(u tokenUse) bool { return u.Write > 30000 && u.Write*2 > u.context() }

func analyze(sessions []session) costReport {
	r := costReport{tools: map[string]float64{}, start: map[string]float64{}, all: sessions}
	for _, s := range sessions {
		n := 0
		for i, q := range s.reqs {
			if !q.counted {
				continue
			}
			n++
			r.read += rateRead * float64(q.u.Read)
			r.write += q.u.writeCost()
			r.out += rateOutput * float64(q.u.Output)
			r.in += float64(q.u.Input)
			r.contextSum += q.u.context()
			r.prefixSum += s.reqs[0].u.context()
			if i > 0 && isRewrite(q.u) {
				r.rewrite += q.u.writeCost()
			}
			if i > 0 && q.u.context()*2 < s.reqs[i-1].u.context() {
				r.compacts++
			}
		}
		if n == 0 {
			continue
		}
		r.sessions++
		r.requests += n
		for k, chars := range s.start {
			r.start[k] += float64(chars) / 4 * float64(n)
		}
		for _, t := range s.results {
			later := max(0, len(s.reqs)-t.at-1)
			r.tools[t.tool] += float64(t.chars) / 4 * (rateWrite5m + rateRead*float64(later))
		}
	}
	return r
}

// What a compaction is assumed to cost, on the careful side: the summary is
// written and read back, and Claude needs a few extra requests to look again
// at things that the summary left out.
const (
	summaryTokens  = 15000
	summaryOutput  = 6000
	recoveryCalls  = 5
	recoveryTokens = 15000
	compactAt      = 0.92 // Claude Code compacts a little before the window is full
)

// simulate estimates the cost of the same sessions if Claude Code compacted
// at window tokens. window 0 repeats what happened.
func simulate(sessions []session, window int) float64 {
	limit := math.Inf(1)
	if window > 0 {
		limit = compactAt * float64(window)
	}
	total := 0.0
	for _, s := range sessions {
		if len(s.reqs) == 0 {
			continue
		}
		base := float64(s.reqs[0].u.context())
		cur := base
		for i, q := range s.reqs {
			ctx, grow, cost := float64(q.u.context()), 0.0, 0.0
			rate := q.u.writeRate()
			if i > 0 {
				prev := float64(s.reqs[i-1].u.context())
				if ctx*2 < prev { // it was compacted here
					cur = math.Min(cur, ctx)
				} else {
					grow = math.Max(0, ctx-prev)
				}
				if cur+grow > limit && cur > base+summaryTokens+recoveryTokens {
					cost += rateRead*cur + rateOutput*summaryOutput // read everything, write the summary
					cur = base + summaryTokens
					cost += rateRead*base + rate*summaryTokens
					cost += recoveryCalls*rateRead*cur + rate*recoveryTokens
					cur += recoveryTokens
				}
				cur += grow
			}
			if i == 0 || isRewrite(q.u) {
				cost += q.u.writeCost() * cur / math.Max(ctx, 1)
			} else {
				cost += rateRead*(cur-grow) + rate*grow
			}
			cost += float64(q.u.Input) + rateOutput*float64(q.u.Output)
			if q.counted {
				total += cost
			}
		}
	}
	return total
}

// saving compares a window with Claude Code's current default. Sessions from
// before that default can be larger, and that part is not ours to claim.
func saving(sessions []session, window int) float64 {
	now := simulate(sessions, defaultWindow)
	if now == 0 {
		return 0
	}
	return 1 - simulate(sessions, window)/now
}

const (
	defaultWindow   = 400000 // Claude Code's own, on models with a 1M window
	suggestedWindow = 200000
)

func loadSessions(root, project string, since time.Time) ([]session, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		if d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if project != "" && !strings.Contains(strings.ToLower(strings.Split(filepath.ToSlash(rel), "/")[0]), strings.ToLower(project)) {
			return nil
		}
		if info, err := d.Info(); err == nil && info.ModTime().After(since) {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	seen := map[string]bool{}
	var out []session
	for _, p := range files {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		out = append(out, readSession(f, seen))
		f.Close()
	}
	return out, nil
}

func formatCost(r costReport, days int) string {
	if r.requests == 0 {
		return "No Claude Code sessions found.\n"
	}
	t := r.total()
	p := func(x float64) float64 { return 100 * x / t }
	var b strings.Builder
	fmt.Fprintf(&b, "Where the cost of your Claude Code sessions goes (last %d days, %d sessions, %d requests)\n\n", days, r.sessions, r.requests)
	fmt.Fprintf(&b, "  %5.1f%%  re-reading the conversation: %dk tokens per request on average, %dk of them before you type anything\n",
		p(r.read), r.contextSum/r.requests/1000, r.prefixSum/r.requests/1000)
	fmt.Fprintf(&b, "  %5.1f%%  adding to it (%.1f%% is writing it all again after a long break)\n", p(r.write+r.in), p(r.rewrite))
	fmt.Fprintf(&b, "  %5.1f%%  what Claude writes\n", p(r.out))

	type kv struct {
		k string
		v float64
	}
	var ts []kv
	sum := 0.0
	for k, v := range r.tools {
		ts = append(ts, kv{k, v})
		sum += v
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].v > ts[j].v })
	fmt.Fprintf(&b, "\nTool results, counted every time they are read, are about %.1f%% of the total:\n", p(sum))
	for i, x := range ts {
		if i == 6 || p(x.v) < 0.1 {
			break
		}
		fmt.Fprintf(&b, "  %5.1f%%  %s\n", p(x.v), x.k)
	}

	fmt.Fprintf(&b, "\nEstimated cost if Claude Code compacted the conversation earlier, against its default (about %dk):\n", defaultWindow/1000)
	for _, w := range []int{300000, 200000, 150000} {
		fmt.Fprintf(&b, "  at %dk  %+.0f%%\n", w/1000, -100*saving(r.all, w))
	}
	if saving(r.all, suggestedWindow) >= 0.10 {
		fmt.Fprintf(&b, "\nTo apply it: tersa tune --window %dk   (undo: tersa tune --undo)\nCompacting replaces older messages with a summary, so Claude can forget details. Between unrelated\ntasks, /clear is better: it costs nothing and starts small.\n", suggestedWindow/1000)
	} else {
		b.WriteString("\nYour sessions are short: there is little to gain from compacting earlier.\n")
	}
	b.WriteString(formatStart(r))
	b.WriteString("\nEstimates from the token counts in your local transcripts and Anthropic's price ratios. Nothing leaves your computer.\n")
	return b.String()
}
