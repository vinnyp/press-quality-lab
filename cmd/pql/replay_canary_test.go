package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
	"testing"
)

// QL57: replay draws a canary again when it clashes with the set's number masks.
func TestReplayCanaryRedraw(t *testing.T) {
	for _, row := range []struct {
		name, first, next, prefix string
		length                    int
		want                      string
	}{
		{"leading_zero", "01234567", "87654321", "", 8, "87654321"},
		{"equals_mask", "2000000000", "8765432100", "", 10, "8765432100"},
		{"inside_mask", "20000010", "87654321", "", 8, "87654321"},
		{"holds_mask", "x2000001009", "x8765432100", "x", 11, "x8765432100"},
		{"forced_zero", "01234567", "09876543", "0", 8, "01234567"},
		{"exhausted_digit", "0", "1", "", 1, "0"},
	} {
		t.Run(row.name, func(t *testing.T) {
			form := strictjson.Object{"prefix": row.prefix, "length": strictjson.Number(strconv.Itoa(row.length)), "alphabet": "digits"}
			calls := 0
			draw := func() (string, error) {
				calls++
				if calls == 1 {
					return row.first, nil
				}
				return row.next, nil
			}
			masks := map[string]bool{"2000000000": true, "2000001009": true}
			used := map[string]bool{}
			if row.name == "exhausted_digit" {
				for _, v := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"} {
					used[v] = true
				}
			}
			got, err := drawReplayCanary(form, draw, used, masks)
			if err != nil || got != row.want {
				t.Fatalf("got %q %v, want %q", got, err, row.want)
			}
		})
	}
}

// QL57: every placement of a canary is drawn by the same rule.
func TestReplayCanaryConfigAllPlacements(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		t.Run(version, func(t *testing.T) {
			sub := replayConfigSubject()
			credentials := liveArray(liveObject(sub["live"])["credentials"])
			liveObject(credentials[0])["form"] = strictjson.Object{"prefix": "", "length": strictjson.Number("20"), "alphabet": "digits"}
			// Every placement first draws a leading zero. In version 2 it then draws
			// a value containing the set's number mask, before the usable canary.
			values := []string{"01234567890123456789", "87654321098765432101", "01234567890123456789", "87654321098765432102", "01234567890123456789", "87654321098765432103"}
			if version == "2" {
				values = []string{"01234567890123456789", "22222222222000000000", "87654321098765432101", "01234567890123456789", "22222222222000000000", "87654321098765432102", "01234567890123456789", "22222222222000000000", "87654321098765432103"}
			}
			index := 0
			draw := func(form strictjson.Object, m *record.Masker, env ...string) (string, error) {
				if form == nil {
					return "pql-synthetic-user", nil
				}
				if index >= len(values) {
					t.Fatal("unexpected extra draw")
				}
				value := values[index]
				index++
				m.AddCredential(value)
				return value, nil
			}
			row := strictjson.Object{"response": strictjson.Object{"body": "2000000000", "body_encoding": "utf8"}, "masks": strictjson.Object{"response_body": strictjson.Array{strictjson.Object{"at": strictjson.Number("0"), "length": strictjson.Number("10"), "value": nil}}}}
			set := &recording.ReplaySet{Facts: strictjson.Object{"recording_version": version}, Exchanges: map[string][]strictjson.Object{}}
			if version == "2" {
				set.Exchanges["seed"] = []strictjson.Object{row}
			}
			p := grade.Planned{Subject: sub, Plan: plan.Plan{Checks: []plan.Check{{Keys: []plan.Object{{"family": "error_path", "probe": "canary_bad_key"}}}}}}
			cfg, _, _, err := buildReplayConfigWithCanary(commandOptions{Mode: "replay"}, p, record.NewMasker(nil, nil), set, draw)
			if err != nil {
				t.Fatal(err)
			}
			c := cfg.Credentials[0]
			if c.Values[0] != "87654321098765432101" || len(c.BadValues) != 1 || c.BadValues[0] != "87654321098765432102" || c.ClosedValue != "87654321098765432103" {
				t.Fatalf("placements %+v", c)
			}
			if index != len(values) {
				t.Fatalf("draws %d want %d", index, len(values))
			}
		})
	}
}
