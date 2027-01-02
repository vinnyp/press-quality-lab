package judge

import (
	"bytes"
	"testing"
)

func assert11(t *testing.T, f fixture) {
	t.Helper()
	f.want["rulebook_version"] = "1.1"
	output, code, defect := Safe(Judge, write(f.in))
	if defect != nil {
		t.Fatal(defect)
	}
	if !bytes.Equal(output, write(f.want)) || code != f.want["exit_code"] {
		t.Fatalf("document differs (exit %d)\n got %s\nwant %s", code, output, write(f.want))
	}
}
func leaveOut(f fixture, id string) {
	f.c(id)["not_run"] = "remote"
	es := array{}
	for _, v := range arr(f.in["evidence"]) {
		if obj(v)["check_id"] != id {
			es = append(es, v)
		}
	}
	f.in["evidence"] = es
	o := f.out(id)
	o["result"], o["rule"], o["reason"] = "not_run", C0, "remote"
}
func remoteFixture() fixture {
	f := conformanceFixture()
	leaveOut(f, "execution")
	f.dim("execution", "NOT-CHECKED", D7a, "remote")
	return f
}
func Test11OptionalFields(t *testing.T) {
	for _, row := range []struct {
		name   string
		fields object
	}{
		{"Omitted", object{}}, {"Null", object{"not_run": nil}},
		{"False", object{"surface": false}}, {"Explicit", object{"not_run": nil, "surface": false}},
		{"Surface", object{"surface": true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := conformanceFixture()
			for k, v := range row.fields {
				f.c("execution")[k] = v
			}
			assert11(t, f)
		})
	}
}
func Test11X3LeftOutEvidence(t *testing.T) {
	for _, outcome := range []string{"held", "not_held", "not_observed"} {
		t.Run(outcome, func(t *testing.T) {
			f := conformanceFixture()
			assert11(t, f)
			f.c("execution")["not_run"] = "remote"
			f.e("execution")["outcome"] = outcome
			if outcome == "not_observed" {
				f.e("execution")["reason"] = "harness_fault"
			}
			f.want = rejectedExpected(X3)
			assert11(t, f)
		})
	}
	// X3 must see every duplicate id and checks outside the requested scope.
	for _, reverse := range []bool{false, true} {
		name := "DuplicateID"
		if reverse {
			name = "DuplicateIDReverse"
		}
		t.Run(name, func(t *testing.T) {
			f := conformanceFixture()
			c := required("execution", "plain", "execution")
			c["not_run"] = "remote"
			if reverse {
				f.in["required"] = append(array{c}, arr(f.in["required"])...)
			} else {
				f.in["required"] = append(arr(f.in["required"]), c)
			}
			f.want = rejectedExpected(X3)
			assert11(t, f)
		})
	}
	t.Run("OutOfScope", func(t *testing.T) {
		f := steeringFixture()
		assert11(t, f)
		c := required("remote", "plain", "execution")
		c["not_run"] = "remote"
		f.in["required"] = append(arr(f.in["required"]), c)
		f.in["evidence"] = array{evidence("remote")}
		f.want = rejectedExpected(X3)
		assert11(t, f)
	})
}
func Test11X5Kinds(t *testing.T) {
	for _, kind := range []string{"prompt", "comparison"} {
		for _, key := range []string{"not_run", "surface"} {
			t.Run(kind+"_"+key, func(t *testing.T) {
				f := steeringFixture()
				id := "prompt"
				if kind == "comparison" {
					f = compareFixture()
					id = "compare"
				}
				assert11(t, f)
				if key == "not_run" {
					f.c(id)[key] = "remote"
				} else {
					f.c(id)[key] = true
				}
				f.want = rejectedExpected(X5)
				output, code := Judge(write(f.in))
				got, ok := readDocument(output, nil)
				if !ok {
					t.Fatalf("X5 invalid document: %s", output)
				}
				if !bytes.Equal(output, write(f.want)) || code != f.want["exit_code"] {
					t.Fatalf("X5 rejection: outcome=%q exit=%d document=%s", str(obj(got)["outcome"]), code, output)
				}
			})
		}
	}
}
func Test11RemoteDimension(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(fixture)
	}{
		{"NotChecked", func(f fixture) {}},
		{"NonCrediting", func(f fixture) {
			f.c("execution")["crediting"] = false
			f.dim("execution", "UNCOVERED", D8, nil)
			f.group("Operability", "GAPPED", G3)
			f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
		}},
		{"Excluded", func(f fixture) {
			leaveOut(f, "idempotency")
			obj(f.in["subject_facts"])["read_only"] = true
			f.dim("idempotency", "N/A", D2, nil)
		}},
		{"Unstated", func(f fixture) {
			leaveOut(f, "idempotency")
			obj(f.in["subject_facts"])["read_only"] = nil
			f.gap("idempotency", "Safety", D3, "placeholder_unfilled")
		}},
		{"Held", func(f fixture) {
			c := required("other", "plain", "execution")
			f.in["required"] = append(arr(f.in["required"]), c)
			f.in["evidence"] = append(arr(f.in["evidence"]), evidence("other"))
			f.want["checks"] = append(arr(f.want["checks"]), expectedCheck("other", "held_crediting", C7, nil))
			sortObjects(arr(f.want["checks"]), "id")
			f.dim("execution", "GREEN", D7, nil)
		}},
		{"Red", func(f fixture) {
			f.c("availability")["dimension"] = "execution"
			f.e("availability")["outcome"] = "not_held"
			o := f.out("availability")
			o["result"], o["rule"] = "failed", C6
			f.dim("availability", "UNCOVERED", D8, nil)
			f.red("execution", "Operability")
		}},
		{"Unobserved", func(f fixture) {
			f.c("availability")["dimension"] = "execution"
			f.e("availability")["outcome"], f.e("availability")["reason"] = "not_observed", "harness_fault"
			o := f.out("availability")
			o["result"], o["rule"], o["reason"] = "unobserved", C2, "harness_fault"
			f.dim("availability", "UNCOVERED", D8, nil)
			f.gap("execution", "Operability", D4, nil)
		}},
		{"Group", func(f fixture) {
			for _, d := range []string{"availability", "graceful-failure", "robustness"} {
				leaveOut(f, d)
				f.dim(d, "NOT-CHECKED", D7a, "remote")
			}
			f.group("Operability", "NOT-CHECKED", G5a)
		}},
		{"IgnoredEmptyFacts", func(f fixture) { f.c("execution")["empty_satisfiable"] = true }},
	} {
		t.Run(row.name, func(t *testing.T) { f := remoteFixture(); row.change(f); assert11(t, f) })
	}
}
func Test11TestedMarkers(t *testing.T) {
	for _, row := range []struct {
		name                       string
		noncredit, tested, failure bool
	}{
		{"Dormant", false, false, false}, {"NonCreditingAlsoUntests", true, false, false},
		{"OnlyTestedStale", false, true, false}, {"UsedUntested", false, false, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := conformanceFixture()
			leaveOut(f, "execution")
			f.c("execution")["crediting"] = !row.noncredit
			c := required("other", "plain", "execution")
			c["record"] = "execution"
			f.in["required"] = append(arr(f.in["required"]), c)
			e := evidence("other")
			f.in["evidence"] = append(arr(f.in["evidence"]), e)
			f.want["checks"] = append(arr(f.want["checks"]), expectedCheck("other", "held_crediting", C7, nil))
			sortObjects(arr(f.want["checks"]), "id")
			f.mark("execution", "execution")
			if row.tested {
				f.c("availability")["dimension"] = "execution"
				f.mark("availability", "execution")
				f.dim("availability", "UNCOVERED", D8, nil)
				f.group("Operability", "GAPPED", G3)
				f.dim("execution", "XPASS", D6, nil)
				f.want["counts"] = object{"xfail": 0, "xpass": 1}
				f.want["stale_markers"] = array{object{"record": "availability", "dimension": "execution"}}
				f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
			}
			if row.failure {
				e["outcome"] = "not_held"
				o := f.out("other")
				o["result"], o["rule"] = "failed_expected", C5
				f.dim("execution", "XFAIL", D5, nil)
				f.group("Operability", "KNOWN-DEFECT", G4)
				f.want["counts"] = object{"xfail": 1, "xpass": 0}
				f.runVerdict("PROVISIONAL", "known-defects", "known_defect", 3)
			}
			assert11(t, f)
		})
	}
}
func Test11SubstantialGreen(t *testing.T) {
	for _, name := range []string{"Red", "Regressed", "NonCreditingRemote", "HelpOnly", "NonSurfaceGreen", "NonCreditingHeld", "ExcludedHeld", "XFailHeld", "OutOfScopeRemote"} {
		t.Run(name, func(t *testing.T) {
			f := remoteFixture()
			for _, v := range arr(f.in["required"]) {
				obj(v)["surface"] = true
			}
			f.c("execution")["surface"] = false
			f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
			switch name {
			case "Red":
				f.e("availability")["outcome"] = "not_held"
				decision(f.out("availability"), "failed", C6, nil)
				f.red("availability", "Operability")
			case "Regressed":
				e := baselineEntry("availability", "plain", "availability", "held")
				f.e("availability")["outcome"] = "not_held"
				f.mark("availability", "availability")
				decision(f.out("availability"), "failed_expected", C5, nil)
				f.dim("availability", "XFAIL", D5, nil)
				f.group("Operability", "KNOWN-DEFECT", G4)
				f.want["counts"] = object{"xfail": 1, "xpass": 0}
				setBaseline(f, array{e}, array{entryClass("availability", "regressed", E3)}, "regressed", R1, expectedNewConformanceExcept("availability"))
				f.runVerdict("FAILED", nil, "red", 1)
			case "NonCreditingRemote":
				f.c("execution")["crediting"] = false
				c := required("other", "plain", "execution")
				c["surface"] = true
				f.in["required"] = append(arr(f.in["required"]), c)
				f.in["evidence"] = append(arr(f.in["evidence"]), evidence("other"))
				f.want["checks"] = append(arr(f.want["checks"]), expectedCheck("other", "held_crediting", C7, nil))
				sortObjects(arr(f.want["checks"]), "id")
				f.dim("execution", "GREEN", D7, nil)
			case "NonSurfaceGreen":
				f.c("availability")["surface"] = false
				f.runVerdict("PASSED", nil, "green", 0)
			case "NonCreditingHeld":
				c := required("other", "plain", "availability")
				c["crediting"] = false
				f.in["required"] = append(arr(f.in["required"]), c)
				f.in["evidence"] = append(arr(f.in["evidence"]), evidence("other"))
				f.want["checks"] = append(arr(f.want["checks"]), expectedCheck("other", "held_non_crediting", C8, nil))
				sortObjects(arr(f.want["checks"]), "id")
			case "ExcludedHeld":
				f.c("idempotency")["surface"] = false
				obj(f.in["subject_facts"])["read_only"] = true
				f.dim("idempotency", "N/A", D2, nil)
			case "XFailHeld":
				f.c("availability")["surface"] = false
				c := required("other", "plain", "availability")
				f.in["required"] = append(arr(f.in["required"]), c)
				e := evidence("other")
				e["outcome"] = "not_held"
				f.in["evidence"] = append(arr(f.in["evidence"]), e)
				f.mark("other", "availability")
				f.want["checks"] = append(arr(f.want["checks"]), expectedCheck("other", "failed_expected", C5, nil))
				sortObjects(arr(f.want["checks"]), "id")
				f.dim("availability", "XFAIL", D5, nil)
				f.group("Operability", "KNOWN-DEFECT", G4)
				f.want["counts"] = object{"xfail": 1, "xpass": 0}
			case "OutOfScopeRemote":
				f.c("execution")["dimension"] = "destructive-guard"
				o := f.out("execution")
				o["result"], o["rule"], o["reason"] = "out_of_scope", nil, nil
				f.dim("execution", "UNCOVERED", D8, nil)
				f.group("Operability", "GAPPED", G3)
			case "HelpOnly":
			}
			assert11(t, f)
			if name == "Red" {
				makeAnchorExpected(f, N2, "red", array{}, nil, array{})
				assert11(t, f)
			}
		})
	}
}
func Test11BaselineVersions(t *testing.T) {
	for _, kind := range []string{"plain", "prompt"} {
		for _, version := range []string{"1.0", "1.1", "1.0-draft", "2.0", ""} {
			t.Run(kind+"_"+testRowName(version), func(t *testing.T) {
				f := conformanceFixture()
				id, d, rule := "execution", "execution", E5
				if kind == "prompt" {
					f = steeringFixture()
					id, d, rule = "prompt", "steering", E10
				}
				e := baselineEntry(id, kind, d, "held")
				e["rulebook_version"] = version
				f.in["baseline"] = object{"entries": array{e}}
				class, result, rollup, next := any("same"), any("not_regressed"), Rule(R3), any(nil)
				if version != "1.0" && version != "1.1" {
					class, result, rollup, next = "not_compared", "not_measured", R2, "re_anchor"
					if kind == "plain" {
						rule = E2
					} else {
						rule = E7
					}
					f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
				}
				ids := array{}
				for _, v := range arr(f.in["required"]) {
					if obj(v)["id"] != id {
						ids = append(ids, obj(v)["id"])
					}
				} // comparison.new is sorted by check id
				for i := 1; i < len(ids); i++ {
					for j := i; j > 0 && str(ids[j]) < str(ids[j-1]); j-- {
						ids[j], ids[j-1] = ids[j-1], ids[j]
					}
				}
				f.want["comparison"] = object{"result": result, "rule": rollup, "next_action": next, "entries": array{object{"check_id": id, "class": class, "rule": rule}}, "new": ids}
				assert11(t, f)
			})
		}
	}
}
func Test11MissingAndRetirement(t *testing.T) {
	for _, kind := range []string{"plain", "prompt"} {
		t.Run(kind, func(t *testing.T) {
			f := remoteFixture()
			e := baselineEntry("execution", kind, "execution", "held")
			e["rulebook_version"] = "unrecognized"
			f.in["baseline"] = object{"entries": array{e}}
			rule := E1
			if kind == "prompt" {
				rule = E6
			}
			ids := array{}
			for _, v := range arr(f.want["checks"]) {
				if obj(v)["id"] != "execution" {
					ids = append(ids, obj(v)["id"])
				}
			}
			f.want["comparison"] = object{"result": "not_measured", "rule": R2, "next_action": "re_anchor", "entries": array{object{"check_id": "execution", "class": "missing", "rule": rule}}, "new": ids}
			f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
			t.Run("Comparison", func(t *testing.T) { assert11(t, f) })
			// Own verdict is PASSED; retiring is the only permission N5 lacks.
			f.want["verdict"] = object{"token": "PASSED", "sub_label": nil, "plain": "green"}
			f.want["exit_code"] = 0
			makeAnchorExpected(f, N5, "unretired_check", array{"execution"}, nil, array{})
			t.Run("N5Refusal", func(t *testing.T) { assert11(t, f) })
			f.in["retired"] = array{"execution"}
			entries := array{}
			for _, v := range conformanceEntries(f) {
				if obj(v)["check_id"] != "execution" {
					obj(v)["rulebook_version"] = "1.1"
					entries = append(entries, v)
				}
			}
			f.want["verdict"] = f.want["own_verdict"]
			makeAnchorExpected(f, N7, nil, array{}, entries, array{e})
			t.Run("RetiredAnchor", func(t *testing.T) { assert11(t, f) })
		})
	}
	t.Run("RetiredWithoutBaseline", func(t *testing.T) {
		f := remoteFixture()
		f.in["retired"] = array{"execution"}
		entries := array{}
		for _, v := range conformanceEntries(f) {
			if obj(v)["check_id"] != "execution" {
				obj(v)["rulebook_version"] = "1.1"
				entries = append(entries, v)
			}
		}
		makeAnchorExpected(f, N7, nil, array{}, entries, array{})
		assert11(t, f)
	})
	t.Run("RetiredMeasuredRejected", func(t *testing.T) {
		f := conformanceFixture()
		f.in["request"] = "anchor"
		f.in["retired"] = array{"execution"}
		f.want = rejectedExpected(X11)
		assert11(t, f)
	})
}

func Test11OutOfScopeDoesNotUntestOrBlock(t *testing.T) {
	f := conformanceFixture()
	for _, v := range arr(f.in["required"]) {
		obj(v)["surface"] = true
	}
	c := required("remote", "plain", "destructive-guard")
	c["not_run"] = "remote"
	f.in["required"] = append(arr(f.in["required"]), c)
	o := expectedCheck("remote", "out_of_scope", "", nil)
	o["rule"] = nil
	f.want["checks"] = append(arr(f.want["checks"]), o)
	sortObjects(arr(f.want["checks"]), "id")
	assert11(t, f)
	// N5 requires retirement of the in-scope baseline entry even when
	// the left-out check is now out of scope.
	e := baselineEntry("remote", "plain", "execution", "held")
	f.in["baseline"] = object{"entries": array{e}}
	entries := conformanceEntries(f)
	for _, v := range entries {
		obj(v)["rulebook_version"] = "1.1"
	}
	makeAnchorExpected(f, N5, "unretired_check", array{"remote"}, nil, array{})
	assert11(t, f)
	f.in["retired"] = array{"remote"}
	f.want["verdict"] = f.want["own_verdict"]
	makeAnchorExpected(f, N7, nil, array{}, entries, array{e})
	assert11(t, f)
}
func Test11XPassSatisfiesSubstantialGreen(t *testing.T) {
	f := remoteFixture()
	for _, v := range arr(f.in["required"]) {
		obj(v)["surface"] = true
	}
	f.c("execution")["surface"] = false
	f.c("availability")["surface"] = false
	f.mark("availability", "availability")
	f.dim("availability", "XPASS", D6, nil)
	f.want["counts"] = object{"xfail": 0, "xpass": 1}
	f.want["stale_markers"] = array{object{"record": "availability", "dimension": "availability"}}
	assert11(t, f)
}

func Test11RemoteSurface(t *testing.T) {
	f := remoteFixture()
	f.c("execution")["surface"] = true
	assert11(t, f)
}

func Test11RemoteWithAgentChecks(t *testing.T) {
	for _, kind := range []string{"Prompt", "Comparison"} {
		for _, plain := range []bool{false, true} {
			name := kind + "Only"
			if plain {
				name = kind + "WithPlain"
			}
			t.Run(name, func(t *testing.T) {
				f := conformanceFixture()
				for _, v := range arr(f.in["required"]) {
					id := str(obj(v)["id"])
					leaveOut(f, id)
					f.dim(id, "NOT-CHECKED", D7a, "remote")
				}
				for _, group := range []string{"Operability", "Correctness", "Conformance", "Usability", "Safety"} {
					f.group(group, "NOT-CHECKED", G5a)
				}
				agent := steeringFixture()
				f.in["scope"], f.want["scope"] = array{"conformance", "steering"}, array{"conformance", "steering"}
				if kind == "Comparison" {
					agent = compareFixture()
					replaceTrials(agent, "A", 16, 0)
					decision(agent.out("compare"), HeldCrediting, K4, nil)
					agent.out("compare")["detail"] = "improved"
					agent.out("compare")["d_lo"], agent.out("compare")["d_hi"] = "0.726197", "1.000000"
					f.in["scope"], f.want["scope"] = array{"conformance", "steering", "compare"}, array{"conformance", "steering", "compare"}
					f.dim("tool-description-efficacy", "GREEN", D7, nil)
				}
				f.in["required"] = append(arr(f.in["required"]), arr(agent.in["required"])...)
				f.in["trials"] = agent.in["trials"]
				f.want["checks"] = append(arr(f.want["checks"]), arr(agent.want["checks"])...)
				f.dim("steering", "GREEN", D7, nil)
				f.group("Steering", "GREEN", G5)
				f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
				if plain {
					f.in["required"] = append(arr(f.in["required"]), required("other", "plain", "availability"))
					f.in["evidence"] = array{evidence("other")}
					f.want["checks"] = append(arr(f.want["checks"]), expectedCheck("other", "held_crediting", C7, nil))
					f.dim("availability", "GREEN", D7, nil)
					f.group("Operability", "GREEN", G5)
					f.runVerdict("PASSED", nil, "green", 0)
				}
				sortObjects(arr(f.want["checks"]), "id")
				assert11(t, f)
			})
		}
	}
}

func Test11AgentAnchorVersions(t *testing.T) {
	for _, kind := range []string{"prompt", "comparison"} {
		t.Run(kind, func(t *testing.T) {
			f := steeringFixture()
			if kind == "comparison" {
				f = allScopeFixture(12)
			}
			out, code := Judge(write(f.in))
			if code != 0 {
				t.Fatalf("control: %d %s", code, out)
			}
			f.in["request"] = "anchor"
			out, code = Judge(write(f.in))
			if code != 0 {
				t.Fatalf("anchor: %d %s", code, out)
			}
			v, ok := readDocument(out, nil)
			if !ok {
				t.Fatal("invalid document")
			}
			entries := arr(obj(obj(obj(v)["anchor"])["baseline"])["entries"])
			found := false
			for _, entry := range entries {
				e := obj(entry)
				if e["kind"] == kind {
					found = true
					if e["rulebook_version"] != "1.1" {
						t.Fatalf("new entry: %s", write(e))
					}
				}
			}
			if !found {
				t.Fatal("missing new entry")
			}
		})
	}
}
func Test11MarkerRecordAndDimension(t *testing.T) {
	for _, name := range []string{"OtherRecord", "OtherDimension"} {
		t.Run(name, func(t *testing.T) {
			f := remoteFixture()
			f.mark("execution", "execution")
			record, dimension := "availability", "execution"
			if name == "OtherRecord" {
				f.c("availability")["dimension"] = "execution"
				f.dim("availability", "UNCOVERED", D8, nil)
			} else {
				record, dimension = "execution", "availability"
				f.c("availability")["record"] = record
			}
			f.mark(record, dimension)
			f.dim(dimension, "XPASS", D6, nil)
			f.group("Operability", "GAPPED", G3)
			f.want["counts"] = object{"xfail": 0, "xpass": 1}
			f.want["stale_markers"] = array{object{"record": record, "dimension": dimension}}
			f.runVerdict("PROVISIONAL", "gaps", "not_measured", 4)
			if name == "OtherDimension" {
				f.group("Operability", "GREEN", G5)
				f.runVerdict("PASSED", nil, "green", 0)
			}
			assert11(t, f)
		})
	}
}
