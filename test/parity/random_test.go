package parity

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aaronflorey/unison-rs/internal/selftest"
)

type historyRound struct {
	Flags  []string   `json:"Flags"`
	Groups [][]FileOp `json:"Groups"`
}

type randomHistory struct {
	Seed   int64          `json:"Seed"`
	Rounds []historyRound `json:"Rounds"`
}

func generateHistory(seed int64, rounds int) randomHistory {
	r := rand.New(rand.NewSource(seed))
	h := randomHistory{Seed: seed}
	names := []string{"plain", "dir/child", "café", "cafe\u0301", "CASE", "case", "space name"}
	preferences := [][]string{nil, {"-prefer", "@A"}, {"-prefer", "@B"}, {"-ignore", "Name case"}, {"-fastcheck=false"}, {"-times=true"}, {"-noupdate", "@B"}}
	for n := range rounds {
		round := historyRound{Flags: preferences[r.Intn(len(preferences))]}
		// Each group is valid independently, so deleting rounds/groups during shrinking
		// cannot turn a sync mismatch into an invalid rename or chmod fixture.
		for side := 1; side <= 2; side++ {
			path := names[r.Intn(len(names))]
			ops := []FileOp{{Op: "rm", Path: path, Side: side}}
			data := fmt.Sprintf("seed=%d round=%d side=%d value=%d\n", seed, n, side, r.Int63())
			write := FileOp{Op: "write", Path: path, Data: data, Side: side, Mtime: 1700000000 + int64(n)*10 + int64(side)}
			switch r.Intn(7) {
			case 0: // deletion
			case 1, 2:
				ops = append(ops, write)
			case 3:
				ops = append(ops, write, FileOp{Op: "chmod", Path: path, Side: side, Mode: 0o600})
			case 4:
				ops = append(ops, FileOp{Op: "mkdir", Path: path, Side: side})
			case 5:
				ops = append(ops, FileOp{Op: "symlink", Path: path, Side: side, Data: "target"})
			case 6:
				ops = append(ops, write, FileOp{Op: "rm", Path: path + "-moved", Side: side}, FileOp{Op: "rename", Path: path, Data: path + "-moved", Side: side})
			}
			round.Groups = append(round.Groups, ops)
		}
		h.Rounds = append(h.Rounds, round)
	}
	return h
}

func (h randomHistory) scenario() Scenario {
	s := Scenario{Name: fmt.Sprintf("seed-%d", h.Seed)}
	for i, round := range h.Rounds {
		step := Step{Name: fmt.Sprintf("round-%d", i), Flags: round.Flags, Expect: Expect{Code: -1}}
		for _, ops := range round.Groups {
			step.Ops = append(step.Ops, ops...)
		}
		for _, flag := range round.Flags {
			if flag == "-times=true" {
				step.Ops = append(step.Ops, FileOp{Op: "write", Path: "time-probe", Data: fmt.Sprintf("time-%d", i), Side: 1, Mtime: 1700010000 + int64(i)*10})
				step.SnapMtime = []string{"time-probe"}
			}
		}
		s.Steps = append(s.Steps, step)
	}
	discarded := []string{"time-probe"}
	for _, path := range []string{"plain", "dir/child", "café", "cafe\u0301", "CASE", "case", "space name"} {
		discarded = append(discarded, path, path+"-moved")
	}
	s.Steps = append(s.Steps, Step{
		Name:  "converge and check independent invariants",
		Flags: []string{"-force", "@A", "-confirmbigdel=false"}, Expect: Expect{Code: 0},
		Invariants: &selftest.Invariants{Discard: discarded},
	})
	return s
}

func TestRandomHistories(t *testing.T) { runRandomHistories(t, localLane, "TestRandomHistories") }

// TestRandomHistoriesSSH replays the same histories with replica b behind
// each engine's own server, so transport failures have separate evidence.
func TestRandomHistoriesSSH(t *testing.T) {
	requireSSH(t)
	runRandomHistories(t, sshLane, "TestRandomHistoriesSSH")
}

// runRandomHistories runs the configured seeds in l. A failing seed is
// minimized by rerunning testName in subprocesses with smaller histories.
func runRandomHistories(t *testing.T, l lane, testName string) {
	if replay := os.Getenv("UNISON_RANDOM_REPLAY"); replay != "" {
		var h randomHistory
		data, err := os.ReadFile(replay)
		must(t, err)
		must(t, json.Unmarshal(data, &h))
		if len(h.Rounds) == 0 {
			t.Fatal("empty replay")
		}
		l.run(t, h.scenario())
		return
	}
	seeds := os.Getenv("UNISON_RANDOM_SEEDS")
	if seeds == "" {
		seeds = "1,2,3"
	}
	rounds := 12
	if value := os.Getenv("UNISON_RANDOM_ROUNDS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 10000 {
			t.Fatal("UNISON_RANDOM_ROUNDS must be 1..10000")
		}
		rounds = n
	}
	// Build once, including for shrinking subprocesses.
	t.Setenv("UNISON_GO_BIN", goBin(t))
	for value := range strings.SplitSeq(seeds, ",") {
		seed, err := strconv.ParseInt(value, 10, 64)
		must(t, err)
		h := generateHistory(seed, rounds)
		if !t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) { l.run(t, h.scenario()) }) {
			replay := t.TempDir() + "/history.json"
			exe, err := os.Executable()
			must(t, err)
			fails := func(candidate randomHistory) bool {
				data, err := json.Marshal(candidate)
				must(t, err)
				must(t, os.WriteFile(replay, data, 0o600))
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, exe, "-test.run=^"+testName+"$", "-test.count=1")
				cmd.Env = append(os.Environ(), "UNISON_RANDOM_REPLAY="+replay)
				output, err := cmd.CombinedOutput()
				// Infrastructure failures are not evidence that a smaller history reproduces.
				return ctx.Err() == nil && err != nil && (strings.Contains(string(output), "decisions differ") || strings.Contains(string(output), "trees differ") || strings.Contains(string(output), "exit mismatch") || strings.Contains(string(output), "leftover transfer temp") || strings.Contains(string(output), "lost old bytes") || strings.Contains(string(output), "not converged") || strings.Contains(string(output), "second sync"))
			}
			if fails(h) {
				for i := 0; i < len(h.Rounds) && len(h.Rounds) > 1; {
					candidate := h
					candidate.Rounds = append(append([]historyRound{}, h.Rounds[:i]...), h.Rounds[i+1:]...)
					if fails(candidate) {
						h = candidate
						i = 0
					} else {
						i++
					}
				}
				for i := range h.Rounds {
					for j := 0; j < len(h.Rounds[i].Groups); {
						candidate := h
						candidate.Rounds = append([]historyRound{}, h.Rounds...)
						candidate.Rounds[i].Groups = append(append([][]FileOp{}, h.Rounds[i].Groups[:j]...), h.Rounds[i].Groups[j+1:]...)
						if fails(candidate) {
							h = candidate
						} else {
							j++
						}
					}
				}
			}
			data, err := json.Marshal(h)
			must(t, err)
			t.Logf("seed=%d minimized replay (save as JSON and set UNISON_RANDOM_REPLAY): %s", seed, data)
		}
	}
}

func TestHistoryGenerator(t *testing.T) {
	a, b := generateHistory(42, 20), generateHistory(42, 20)
	if !reflect.DeepEqual(a, b) || len(a.scenario().Steps) != 21 {
		t.Fatal("history is not reproducible")
	}
	if reflect.DeepEqual(a, generateHistory(43, 20)) {
		t.Fatal("seed has no effect")
	}
	for _, round := range a.Rounds {
		for _, group := range round.Groups {
			root := t.TempDir()
			for _, op := range group {
				applyOp(t, root, op)
			}
		}
	}
}
