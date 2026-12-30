package collectionkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/judge"
)

const offlineKit = "../../" + kitpath.Certified
const currentKit = "../../" + kitpath.Current
const currentJudge = "../../docs/specs/judge"

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func decode(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

// enumSites checks references at their use sites as well as definitions.
func enumSites(t *testing.T, root any, v any, path string, found map[string][]any, refs map[string]bool) {
	t.Helper()
	switch node := v.(type) {
	case map[string]any:
		if ref, ok := node["$ref"].(string); ok && strings.HasPrefix(ref, "#/") {
			if refs[ref] {
				t.Fatalf("cyclic reference %s", ref)
			}
			target := root
			for _, part := range strings.Split(ref[2:], "/") {
				switch node := target.(type) {
				case map[string]any:
					var ok bool
					target, ok = node[strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")]
					if !ok {
						t.Fatalf("missing reference %s", ref)
					}
				case []any:
					index, err := strconv.Atoi(part)
					if err != nil || index < 0 || index >= len(node) {
						t.Fatalf("invalid reference %s", ref)
					}
					target = node[index]
				default:
					t.Fatalf("invalid reference %s", ref)
				}
			}
			next := map[string]bool{}
			for k, v := range refs {
				next[k] = v
			}
			next[ref] = true
			enumSites(t, root, target, path, found, next)
		}
		if values, ok := node["enum"].([]any); ok {
			found[path] = values
		}
		if value, ok := node["const"]; ok {
			found[path] = append(found[path], value)
		}
		for key, child := range node {
			enumSites(t, root, child, path+"/"+key, found, refs)
		}
	case []any:
		for i, child := range node {
			enumSites(t, root, child, fmt.Sprintf("%s/%d", path, i), found, refs)
		}
	}
}

func TestJudgeSchemaCopies(t *testing.T) {
	for _, name := range []string{"judge-input.schema.json", "judge-output.schema.json"} {
		kitRun(t, strings.ReplaceAll(name, ".", "_"), func(t *testing.T) {
			if !bytes.Equal(read(t, filepath.Join(currentKit, "schema", name)), read(t, filepath.Join(currentJudge, "schema", name))) {
				t.Fatal("schema differs from current judge")
			}
		})
	}
}
func TestSchemaEnums(t *testing.T) {
	kitRun(t, "offline", func(t *testing.T) { testSchemaEnums(t, offlineKit) })
	kitRun(t, "current", func(t *testing.T) { testSchemaEnums(t, currentKit) })
}
func testSchemaEnums(t *testing.T, schemaKit string) {
	type policy struct{ oracle, site, owned string }
	policies := map[string]policy{
		// Collection 1.4 output formats and recorded behaviour.
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/7/if/properties/probe":                                             {owned: "[\"unknown_flag\",\"flag_named\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/7/then/else/properties/parameters/properties/flag":                 {owned: "[\"--pql-no-such-flag-7b3e\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/8/if/properties/probe":                                             {owned: "[\"long_argument\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/8/then/else/properties/parameters/properties/length":               {owned: "[4096]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/9/if/properties/probe":                                             {owned: "[\"refusal\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/properties/parameters/anyOf/6/properties/flag":                           {owned: "[\"--pql-no-such-flag-7b3e\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/properties/parameters/anyOf/7/properties/length":                         {owned: "[4096]"},
		"baseline.schema.json/allOf/0/if/properties/baseline_version":                                                                            {owned: "[\"1.2\",\"1.3\"]"},
		"baseline.schema.json/allOf/0/then/properties/preimages/additionalProperties/properties/probe/not":                                       {owned: "[\"unknown_flag\",\"flag_named\",\"long_argument\",\"refusal\"]"},
		"baseline.schema.json/then/else/if/properties/baseline_version":                                                                          {owned: "[\"1.3\"]"},
		"baseline.schema.json/then/else/then/properties/spec_version":                                                                            {owned: "[\"1.3\"]"},
		"behaviour.schema.json/$defs/key/oneOf/0/allOf/1/then/properties/home":                                                                   {owned: "[\"seed\"]"},
		"behaviour.schema.json/$defs/key/oneOf/0/properties/refusal/properties/role":                                                             {owned: "[\"read_first\",\"unconfirmed\",\"read_refused\",\"flag\",\"confirmed\",\"read_confirmed\",\"read_last\",\"read_repeat\"]"},
		"behaviour.schema.json/allOf/0/if/properties/behaviour_version":                                                                          {owned: "[\"1.0\"]"},
		"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/confined/items/allOf/0/if/properties/stdout/properties/cut":  {owned: "[true]"},
		"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/confined/items/allOf/1/if/properties/stderr/properties/cut":  {owned: "[true]"},
		"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/unconfined/then/allOf/0/if/properties/stdout/properties/cut": {owned: "[true]"},
		"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/unconfined/then/allOf/1/if/properties/stderr/properties/cut": {owned: "[true]"},
		"behaviour.schema.json/properties/invocations/items/properties/key/oneOf/0/allOf/1/then/properties/home":                                 {owned: "[\"seed\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/key/oneOf/0/properties/refusal/properties/role":                           {owned: "[\"read_first\",\"unconfirmed\",\"read_refused\",\"flag\",\"confirmed\",\"read_confirmed\",\"read_last\",\"read_repeat\"]"},

		"baseline.schema.json/$defs/live_preimage/properties/family":                             {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\",\"exclusion\",null]"},
		"baseline.schema.json/$defs/live_preimage/properties/probe":                              {owned: "[\"remote\",\"store\",\"key_unset\",\"canary_bad_key\",\"injected_429\",\"injected_5xx\",\"closed_port\",\"start\",\"listing\",\"call\",\"invalid\",\"recovers\",\"bounding\",\"forced_budget\",\"run\",\"list\",\"search\",\"nonsense\",\"count\",\"completeness\",\"enumeration\",\"hints\",\"gap\",null]"},
		"baseline.schema.json/$defs/live_preimage/properties/scheme":                             {owned: "[\"pql-check-id-live-1\"]"},
		"baseline.schema.json/properties/baseline/properties/entries/items/properties/dimension": {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"baseline.schema.json/properties/baseline/properties/entries/items/properties/kind":      {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/kind"},
		"baseline.schema.json/properties/baseline/properties/entries/items/properties/result":    {oracle: "judge-input.schema.json", site: "/properties/baseline/oneOf/1/properties/entries/items/properties/result"},
		"baseline.schema.json/properties/baseline/properties/entries/items/properties/tier":      {oracle: "judge-input.schema.json", site: "/properties/evidence/items/properties/tier"},
		"baseline.schema.json/properties/baseline_version":                                       {owned: "[\"1.2\",\"1.3\",\"1.4\",\"1.5\"]"},

		"baseline.schema.json/properties/preimages/additionalProperties/allOf/0/if/properties/probe":                                                                                {owned: "[\"discovery\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/1/if/properties/probe":                                                                                {owned: "[\"bare\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/2/if/properties/probe":                                                                                {owned: "[\"byte_bound\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/3/if/properties/probe":                                                                                {owned: "[\"exit_codes\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/4/if/properties/probe":                                                                                {owned: "[\"planted_secret\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/4/then/properties/parameters/anyOf/1/properties/kind":                                                 {owned: "[\"credential\",\"seeded_state\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/5/if/properties/probe":                                                                                {owned: "[\"store_unchanged\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/allOf/6/if/properties/probe":                                                                                {owned: "[null]"},
		"baseline.schema.json/properties/preimages/additionalProperties/properties/parameters/anyOf/4/properties/kind":                                                              {owned: "[\"credential\",\"seeded_state\"]"},
		"baseline.schema.json/properties/preimages/additionalProperties/properties/probe":                                                                                           {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"planted_secret\",\"store_unchanged\",\"unknown_flag\",\"flag_named\",\"long_argument\",\"refusal\",null]"},
		"baseline.schema.json/properties/preimages/additionalProperties/properties/scheme":                                                                                          {owned: "[\"pql-check-id-1\"]"},
		"baseline.schema.json/properties/spec_version":                                                                                                                              {owned: "[\"1.2\",\"1.3\",\"1.4\",\"1.5\"]"},
		"baseline.schema.json/properties/standings/additionalProperties/oneOf/0":                                                                                                    {owned: "[\"made_under_1_0\"]"},
		"baseline.schema.json/properties/standings/additionalProperties/oneOf/1/oneOf/0/properties/standing":                                                                        {owned: "[\"named\"]"},
		"baseline.schema.json/properties/standings/additionalProperties/oneOf/1/oneOf/1/properties/standing":                                                                        {owned: "[\"flagged\"]"},
		"baseline.schema.json/properties/standings/additionalProperties/oneOf/1/properties/promotions/items/properties/arch":                                                        {owned: "[\"arm64\"]"},
		"baseline.schema.json/properties/standings/additionalProperties/oneOf/1/properties/standing":                                                                                {owned: "[\"named\",\"flagged\"]"},
		"baseline.schema.json/properties/standings/additionalProperties/oneOf/2/properties/standing":                                                                                {owned: "[\"none\"]"},
		"behaviour.schema.json/$defs/end/oneOf/0/properties/kind":                                                                                                                   {owned: "[\"exit\"]"},
		"behaviour.schema.json/$defs/end/oneOf/1/if/properties/signal":                                                                                                              {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/$defs/end/oneOf/1/properties/kind":                                                                                                                   {owned: "[\"signal\"]"},
		"behaviour.schema.json/$defs/end/oneOf/1/then/properties/by":                                                                                                                {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/$defs/run/properties/end/oneOf/0/properties/kind":                                                                                                    {owned: "[\"exit\"]"},
		"behaviour.schema.json/$defs/run/properties/end/oneOf/1/if/properties/signal":                                                                                               {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/$defs/run/properties/end/oneOf/1/properties/kind":                                                                                                    {owned: "[\"signal\"]"},
		"behaviour.schema.json/$defs/run/properties/end/oneOf/1/then/properties/by":                                                                                                 {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/if/properties/change":                                                                     {owned: "[\"created\",\"modified\"]"},
		"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/if/properties/kind":                                                                       {owned: "[\"file\"]"},
		"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/properties/change":                                                                        {owned: "[\"created\",\"modified\",\"removed\"]"},
		"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/properties/kind":                                                                          {owned: "[\"file\",\"directory\",\"link\",\"special\"]"},
		"behaviour.schema.json/$defs/run/properties/leak_scan/properties/leaks/items/properties/encoding":                                                                           {owned: "[\"plain\",\"base64\",\"base64-nopad\",\"base64url\",\"base64url-nopad\",\"hex-lower\",\"hex-upper\",\"percent-upper\",\"percent-lower\"]"},
		"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind":                                                         {owned: "[\"exit\"]"},
		"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal":                                                    {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind":                                                         {owned: "[\"signal\"]"},
		"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by":                                                      {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/$defs/run/properties/stderr/if/properties/cut":                                                                                                       {owned: "[false]"},
		"behaviour.schema.json/$defs/run/properties/stdout/if/properties/cut":                                                                                                       {owned: "[false]"},
		"behaviour.schema.json/$defs/stream/if/properties/cut":                                                                                                                      {owned: "[false]"},
		"behaviour.schema.json/if/properties/violating":                                                                                                                             {owned: "[true]"},
		"behaviour.schema.json/properties/behaviour_version":                                                                                                                        {owned: "[\"1.0\",\"1.1\",\"1.2\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/0/properties/kind":                                                       {owned: "[\"exit\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/1/if/properties/signal":                                                  {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/1/properties/kind":                                                       {owned: "[\"signal\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/1/then/properties/by":                                                    {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/if/properties/change":                        {owned: "[\"created\",\"modified\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/if/properties/kind":                          {owned: "[\"file\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/properties/change":                           {owned: "[\"created\",\"modified\",\"removed\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/properties/kind":                             {owned: "[\"file\",\"directory\",\"link\",\"special\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/leak_scan/properties/leaks/items/properties/encoding":                              {owned: "[\"plain\",\"base64\",\"base64-nopad\",\"base64url\",\"base64url-nopad\",\"hex-lower\",\"hex-upper\",\"percent-upper\",\"percent-lower\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind":            {owned: "[\"exit\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal":       {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind":            {owned: "[\"signal\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by":         {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/stderr/if/properties/cut":                                                          {owned: "[false]"},
		"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/stdout/if/properties/cut":                                                          {owned: "[false]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/0/properties/kind":                                                   {owned: "[\"exit\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/1/if/properties/signal":                                              {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/1/properties/kind":                                                   {owned: "[\"signal\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/1/then/properties/by":                                                {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/if/properties/change":                    {owned: "[\"created\",\"modified\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/if/properties/kind":                      {owned: "[\"file\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/properties/change":                       {owned: "[\"created\",\"modified\",\"removed\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/properties/kind":                         {owned: "[\"file\",\"directory\",\"link\",\"special\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/leak_scan/properties/leaks/items/properties/encoding":                          {owned: "[\"plain\",\"base64\",\"base64-nopad\",\"base64url\",\"base64url-nopad\",\"hex-lower\",\"hex-upper\",\"percent-upper\",\"percent-lower\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind":        {owned: "[\"exit\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal":   {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind":        {owned: "[\"signal\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by":     {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/stderr/if/properties/cut":                                                      {owned: "[false]"},
		"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/stdout/if/properties/cut":                                                      {owned: "[false]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/0/properties/kind":                                                 {owned: "[\"exit\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/1/if/properties/signal":                                            {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/1/properties/kind":                                                 {owned: "[\"signal\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/1/then/properties/by":                                              {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/if/properties/change":                  {owned: "[\"created\",\"modified\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/if/properties/kind":                    {owned: "[\"file\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/properties/change":                     {owned: "[\"created\",\"modified\",\"removed\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/properties/kind":                       {owned: "[\"file\",\"directory\",\"link\",\"special\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/leak_scan/properties/leaks/items/properties/encoding":                        {owned: "[\"plain\",\"base64\",\"base64-nopad\",\"base64url\",\"base64url-nopad\",\"hex-lower\",\"hex-upper\",\"percent-upper\",\"percent-lower\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind":      {owned: "[\"exit\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal": {owned: "[\"SIGKILL\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind":      {owned: "[\"signal\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by":   {owned: "[\"confinement\",\"budget\",\"memory\",\"code_signing\",\"before_marker\"]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/stderr/if/properties/cut":                                                    {owned: "[false]"},
		"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/stdout/if/properties/cut":                                                    {owned: "[false]"},
		"case.schema.json/$defs/baseline_standing/oneOf/1/properties/overall":                                                                                                       {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/$defs/derivation_expect/properties/exit_code":                                                                                                             {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/$defs/host/properties/confinement/oneOf/0/properties/applied":                                                                                             {owned: "[true]"},
		"case.schema.json/$defs/host/properties/confinement/oneOf/1/properties/applied":                                                                                             {owned: "[false]"},
		"case.schema.json/$defs/host/properties/kill_attribution/items/properties/by":                                                                                               {owned: "[\"memory\",\"code_signing\",\"engine\"]"},
		"case.schema.json/$defs/host/properties/known_fast":                                                                                                                         {owned: "[\"within\",\"over\"]"},
		"case.schema.json/$defs/host/properties/private_copy":                                                                                                                       {owned: "[\"unchanged\",\"changed\"]"},
		"case.schema.json/$defs/host/properties/read_calibration":                                                                                                                   {owned: "[\"moved\",\"not_moved\"]"},
		"case.schema.json/$defs/host/properties/read_control":                                                                                                                       {owned: "[\"killed\",\"not_killed\"]"},
		"case.schema.json/$defs/host/properties/self_test":                                                                                                                          {owned: "[\"passed\",\"failed\"]"},
		"case.schema.json/$defs/host/properties/home_inspection":                                                                                                                    {owned: "[\"finished\",\"not_finished\"]"},
		"case.schema.json/$defs/host/properties/store_control":                                                                                                                      {owned: "[\"detected\",\"not_detected\"]"},
		"case.schema.json/$defs/host/properties/system/properties/binary_commit/oneOf/1":                                                                                            {owned: "[\"unknown\"]"},
		"case.schema.json/$defs/host/properties/system/properties/kind":                                                                                                             {owned: "[\"macos\",\"other\"]"},
		"case.schema.json/$defs/host/properties/variants/properties/computation/oneOf/0/properties/applied":                                                                         {owned: "[true]"},
		"case.schema.json/$defs/host/properties/variants/properties/computation/oneOf/1/properties/applied":                                                                         {owned: "[false]"},
		"case.schema.json/$defs/host/properties/variants/properties/subject/oneOf/0/properties/applied":                                                                             {owned: "[true]"},
		"case.schema.json/$defs/host/properties/variants/properties/subject/oneOf/1/properties/applied":                                                                             {owned: "[false]"},
		"case.schema.json/$defs/judge_expect/properties/baseline_standing/oneOf/1/properties/overall":                                                                               {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/$defs/judge_expect/properties/exit_code":                                                                                                                  {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/$defs/judge_expect_ended/properties/baseline_standing/oneOf/1/properties/overall":                                                                         {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/$defs/judge_expect_ended/properties/exit_code":                                                                                                            {owned: "[70]"},
		"case.schema.json/$defs/judge_expect_ended/properties/judge_exit_code":                                                                                                      {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/$defs/judge_expect_ended/properties/machine_facts":                                                                                                        {owned: "[true]"},
		"case.schema.json/$defs/judge_expect_live/properties/baseline_standing/oneOf/1/properties/overall":                                                                          {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/$defs/judge_expect_live/properties/exit_code":                                                                                                             {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/$defs/judge_expect_live/properties/machine_facts":                                                                                                         {owned: "[true]"},
		"case.schema.json/$defs/live/properties/approval":                                                                                                                           {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/$defs/live/properties/seams/items/properties/name":                                                                                                        {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/$defs/live_expect/properties/causes/items/properties/cause":                                                                                               {owned: "[\"real_home_changed\",\"remote_failed\",\"remote_refused\",\"derived_credential_refused\",\"remote_state_differs\",\"foreign_credential\",\"remote_slow\",\"calls_exceeded\",\"host_slow\",\"remote_data_changed\",\"empty_comparison\",\"exchange_bound\",\"recording_bound\",\"bypass\",\"record_key_unexplained\",\"unattributed_exchange\",\"relay_refused_request\",\"relay_fault\",\"not_recorded\",\"recording_unusable\",\"recorded_body_broken\",\"replay_diverged\",\"discovery_request\",\"stimulus_status\",\"fault_not_served\",\"fallback_unverifiable\",\"fallback_not_taken\",\"sync_ended\",\"store_not_read_alone\",\"listing_truncated\",\"record_floor\",\"budget_fits\",\"budget_diverged\",\"unbudgeted_error\",\"runs_not_comparable\",\"mcp_input_required\",\"mcp_server_ended\",\"key_short\",\"no_read_proof\",\"scan_bound\",\"rows_cut\",\"rows_unreadable\",\"zero_rows\",\"listing_incomplete\",\"no_credit_left\",\"placeholder_unfilled\",\"data_fit_in_read\",\"unbudgeted_truncated\",\"result_cut\",\"search_sample_empty\",\"canary_form_short\"]"},
		"case.schema.json/$defs/live_plan_only/properties/approval":                                                                                                                 {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/$defs/live_plan_only/properties/plan_only":                                                                                                                {owned: "[true]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/properties/name":                                                                                              {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/$defs/live_unset/properties/approval":                                                                                                                     {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/properties/name":                                                                                                  {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/0/properties/baseline_standing/oneOf/1/properties/overall":                                                           {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/0/properties/exit_code":                                                                                              {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/0/properties/machine_facts":                                                                                          {owned: "[true]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/1/properties/baseline_standing/oneOf/1/properties/overall":                                                           {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/1/properties/exit_code":                                                                                              {owned: "[70]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/1/properties/judge_exit_code":                                                                                        {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/1/properties/machine_facts":                                                                                          {owned: "[true]"},
		"case.schema.json/allOf/0/else/properties/expect/oneOf/2/properties/exit_code":                                                                                              {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/approval":                                                                                {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/properties/name":                                                             {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/approval":                                                                                {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/plan_only":                                                                               {owned: "[true]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/properties/name":                                                             {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/approval":                                                                                {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/properties/name":                                                             {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/verifier":                                                                                                        {owned: "[null]"},
		"case.schema.json/allOf/0/else/properties/live_expect/properties/causes/items/properties/cause":                                                                             {owned: "[\"real_home_changed\",\"remote_failed\",\"remote_refused\",\"derived_credential_refused\",\"remote_state_differs\",\"foreign_credential\",\"remote_slow\",\"calls_exceeded\",\"host_slow\",\"remote_data_changed\",\"empty_comparison\",\"exchange_bound\",\"recording_bound\",\"bypass\",\"record_key_unexplained\",\"unattributed_exchange\",\"relay_refused_request\",\"relay_fault\",\"not_recorded\",\"recording_unusable\",\"recorded_body_broken\",\"replay_diverged\",\"discovery_request\",\"stimulus_status\",\"fault_not_served\",\"fallback_unverifiable\",\"fallback_not_taken\",\"sync_ended\",\"store_not_read_alone\",\"listing_truncated\",\"record_floor\",\"budget_fits\",\"budget_diverged\",\"unbudgeted_error\",\"runs_not_comparable\",\"mcp_input_required\",\"mcp_server_ended\",\"key_short\",\"no_read_proof\",\"scan_bound\",\"rows_cut\",\"rows_unreadable\",\"zero_rows\",\"listing_incomplete\",\"no_credit_left\",\"placeholder_unfilled\",\"data_fit_in_read\",\"unbudgeted_truncated\",\"result_cut\",\"search_sample_empty\",\"canary_form_short\"]"},
		"case.schema.json/allOf/0/if/properties/input/properties/mode":                                                                                                              {owned: "[\"offline\"]"},
		"case.schema.json/allOf/0/then/properties/input/properties/verifier":                                                                                                        {owned: "[\"real\",\"scripted\"]"},
		"case.schema.json/allOf/1/if/properties/input/properties/mode":                                                                                                              {owned: "[\"replay\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/approval":                                                                                        {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/properties/name":                                                                     {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/allOf/2/then/properties/kind":                                                                                                                             {owned: "[\"derivation-only\"]"},
		"case.schema.json/else/properties/expect/properties/exit_code":                                                                                                              {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/if/properties/kind": {owned: "[\"judge-checked\"]"},
		"case.schema.json/properties/expect/oneOf/0/properties/baseline_standing/oneOf/1/properties/overall":                              {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/properties/expect/oneOf/0/properties/exit_code":                                                                 {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/properties/expect/oneOf/1/properties/baseline_standing/oneOf/1/properties/overall":                              {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/properties/expect/oneOf/1/properties/exit_code":                                                                 {owned: "[70]"},
		"case.schema.json/properties/expect/oneOf/1/properties/judge_exit_code":                                                           {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/properties/expect/oneOf/1/properties/machine_facts":                                                             {owned: "[true]"},
		"case.schema.json/properties/expect/oneOf/2/properties/exit_code":                                                                 {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/properties/input/if/properties/verifier":                                                                        {owned: "[\"scripted\"]"},
		"case.schema.json/properties/input/properties/fixtures/items/allOf/0/if/properties/kind":                                          {owned: "[\"link\"]"},
		"case.schema.json/properties/input/properties/fixtures/items/allOf/1/if/properties/kind":                                          {owned: "[\"special_file\"]"},
		"case.schema.json/properties/input/properties/fixtures/items/properties/kind":                                                     {owned: "[\"link\",\"special_file\",\"oversized_output\",\"invalid_bytes\",\"planted_secret\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/confinement/oneOf/0/properties/applied":                     {owned: "[true]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/confinement/oneOf/1/properties/applied":                     {owned: "[false]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/kill_attribution/items/properties/by":                       {owned: "[\"memory\",\"code_signing\",\"engine\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/known_fast":                                                 {owned: "[\"within\",\"over\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/private_copy":                                               {owned: "[\"unchanged\",\"changed\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/read_calibration":                                           {owned: "[\"moved\",\"not_moved\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/read_control":                                               {owned: "[\"killed\",\"not_killed\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/self_test":                                                  {owned: "[\"passed\",\"failed\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/home_inspection":                                            {owned: "[\"finished\",\"not_finished\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/store_control":                                              {owned: "[\"detected\",\"not_detected\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/system/properties/binary_commit/oneOf/1":                    {owned: "[\"unknown\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/system/properties/kind":                                     {owned: "[\"macos\",\"other\"]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/computation/oneOf/0/properties/applied": {owned: "[true]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/computation/oneOf/1/properties/applied": {owned: "[false]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/subject/oneOf/0/properties/applied":     {owned: "[true]"},
		"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/subject/oneOf/1/properties/applied":     {owned: "[false]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/approval":                                                   {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/properties/name":                                {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/approval":                                                   {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/plan_only":                                                  {owned: "[true]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/properties/name":                                {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/approval":                                                   {owned: "[\"digest\",\"missing\",\"mismatch\",\"reused\",\"not_needed\",\"unknown\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/properties/name":                                {owned: "[\"tls-root\",\"tls-verify-fail\",\"exchange-bound\",\"relay-stop\",\"account-home\",\"known-fast\",\"origin-map\",\"subject-lock\",\"live-agent\",\"trial-timeout\",\"clock\"]"},
		"case.schema.json/properties/input/properties/mode":                                                                               {owned: "[\"offline\",\"live\",\"replay\"]"},
		"case.schema.json/properties/input/properties/request":                                                                            {oracle: "judge-input.schema.json", site: "/properties/request"},
		"case.schema.json/properties/input/properties/scope/items":                                                                        {oracle: "judge-output.schema.json", site: "/properties/scope/items"},
		"case.schema.json/properties/input/properties/verifier":                                                                           {owned: "[\"real\",\"scripted\",null]"},
		"case.schema.json/properties/input/then/properties/host/properties/confinement/oneOf/0/properties/applied":                        {owned: "[true]"},
		"case.schema.json/properties/input/then/properties/host/properties/confinement/oneOf/1/properties/applied":                        {owned: "[false]"},
		"case.schema.json/properties/input/then/properties/host/properties/kill_attribution/items/properties/by":                          {owned: "[\"memory\",\"code_signing\",\"engine\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/known_fast":                                                    {owned: "[\"within\",\"over\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/private_copy":                                                  {owned: "[\"unchanged\",\"changed\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/read_calibration":                                              {owned: "[\"moved\",\"not_moved\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/read_control":                                                  {owned: "[\"killed\",\"not_killed\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/self_test":                                                     {owned: "[\"passed\",\"failed\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/home_inspection":                                               {owned: "[\"finished\",\"not_finished\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/store_control":                                                 {owned: "[\"detected\",\"not_detected\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/system/properties/binary_commit/oneOf/1":                       {owned: "[\"unknown\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/system/properties/kind":                                        {owned: "[\"macos\",\"other\"]"},
		"case.schema.json/properties/input/then/properties/host/properties/variants/properties/computation/oneOf/0/properties/applied":    {owned: "[true]"},
		"case.schema.json/properties/input/then/properties/host/properties/variants/properties/computation/oneOf/1/properties/applied":    {owned: "[false]"},
		"case.schema.json/properties/input/then/properties/host/properties/variants/properties/subject/oneOf/0/properties/applied":        {owned: "[true]"},
		"case.schema.json/properties/input/then/properties/host/properties/variants/properties/subject/oneOf/1/properties/applied":        {owned: "[false]"},
		"case.schema.json/properties/kind": {owned: "[\"judge-checked\",\"derivation-only\"]"},
		"case.schema.json/properties/live_expect/oneOf/1/properties/causes/items/properties/cause":                                                                           {owned: "[\"real_home_changed\",\"remote_failed\",\"remote_refused\",\"derived_credential_refused\",\"remote_state_differs\",\"foreign_credential\",\"remote_slow\",\"calls_exceeded\",\"host_slow\",\"remote_data_changed\",\"empty_comparison\",\"exchange_bound\",\"recording_bound\",\"bypass\",\"record_key_unexplained\",\"unattributed_exchange\",\"relay_refused_request\",\"relay_fault\",\"not_recorded\",\"recording_unusable\",\"recorded_body_broken\",\"replay_diverged\",\"discovery_request\",\"stimulus_status\",\"fault_not_served\",\"fallback_unverifiable\",\"fallback_not_taken\",\"sync_ended\",\"store_not_read_alone\",\"listing_truncated\",\"record_floor\",\"budget_fits\",\"budget_diverged\",\"unbudgeted_error\",\"runs_not_comparable\",\"mcp_input_required\",\"mcp_server_ended\",\"key_short\",\"no_read_proof\",\"scan_bound\",\"rows_cut\",\"rows_unreadable\",\"zero_rows\",\"listing_incomplete\",\"no_credit_left\",\"placeholder_unfilled\",\"data_fit_in_read\",\"unbudgeted_truncated\",\"result_cut\",\"search_sample_empty\",\"canary_form_short\"]"},
		"case.schema.json/then/properties/expect/oneOf/0/properties/baseline_standing/oneOf/1/properties/overall":                                                            {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/then/properties/expect/oneOf/0/properties/exit_code":                                                                                               {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/then/properties/expect/oneOf/1/properties/baseline_standing/oneOf/1/properties/overall":                                                            {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"case.schema.json/then/properties/expect/oneOf/1/properties/exit_code":                                                                                               {owned: "[70]"},
		"case.schema.json/then/properties/expect/oneOf/1/properties/judge_exit_code":                                                                                         {owned: "[0,1,2,3,4,5,6,64,70]"},
		"case.schema.json/then/properties/expect/oneOf/1/properties/machine_facts":                                                                                           {owned: "[true]"},
		"census-catalog.schema.json/$defs/answer/properties/accepted":                                                                                                        {owned: "[\"allowed\",\"refused\"]"},
		"census-catalog.schema.json/properties/catalog_version":                                                                                                              {owned: "[\"1\"]"},
		"census-catalog.schema.json/properties/entries/items/properties/computation/properties/accepted":                                                                     {owned: "[\"allowed\",\"refused\"]"},
		"census-catalog.schema.json/properties/entries/items/properties/subject/properties/accepted":                                                                         {owned: "[\"allowed\",\"refused\"]"},
		"json-report.schema.json/properties/baseline_standing/oneOf/0":                                                                                                       {owned: "[\"named\",\"flagged\",\"no_entries\",\"made_under_1_0\",\"none\"]"},
		"json-report.schema.json/properties/host/oneOf/0":                                                                                                                    {owned: "[\"not_determined\"]"},
		"json-report.schema.json/properties/mode":                                                                                                                            {owned: "[\"offline\",\"live\",\"replay\",\"not_determined\"]"},
		"json-report.schema.json/properties/refusal/oneOf/1/properties/cause":                                                                                                {owned: "[\"unknown_mode\",\"mode_usage\",\"live_declarations_missing\",\"key_missing\",\"credential_form_mismatch\",\"baseline_set_gone\",\"baseline_other_set\",\"recording_unreadable\",\"recording_location\",\"identity_check\",\"approval_declined\",\"approval_missing\",\"approval_mismatch\",\"nonce_unknown\",\"nonce_expired\",\"nonce_consumed\",\"copy_changed\",\"real_home_unreadable\",\"relay_unusable\",\"relay_bind\",\"steering_declarations_missing\",\"subject_locked\",\"steering_cap_missing\",\"agent_policy_managed\",\"agent_unavailable\",\"model_unpriced\",\"agent_script_unreadable\"]"},
		"json-report.schema.json/properties/report_version":                                                                                                                  {owned: "[\"5\"]"},
		"json-report.schema.json/properties/standing/oneOf/0":                                                                                                                {owned: "[\"not_determined\"]"},
		"named-list.schema.json/$defs/header/properties/format_version":                                                                                                      {owned: "[\"1\"]"},
		"named-list.schema.json/$defs/promotion/properties/arch":                                                                                                             {owned: "[\"arm64\"]"},
		"named-list.schema.json/$defs/promotion/properties/kind":                                                                                                             {owned: "[\"promotion\"]"},
		"named-list.schema.json/$defs/withdrawal/properties/kind":                                                                                                            {owned: "[\"withdrawal\"]"},
		"named-list.schema.json/oneOf/0/properties/format_version":                                                                                                           {owned: "[\"1\"]"},
		"named-list.schema.json/oneOf/1/properties/arch":                                                                                                                     {owned: "[\"arm64\"]"},
		"named-list.schema.json/oneOf/1/properties/kind":                                                                                                                     {owned: "[\"promotion\"]"},
		"named-list.schema.json/oneOf/2/properties/kind":                                                                                                                     {owned: "[\"withdrawal\"]"},
		"promotion-fixture.schema.json/properties/expect/oneOf/0/properties/result":                                                                                          {owned: "[\"accepted\"]"},
		"promotion-fixture.schema.json/properties/expect/oneOf/1/properties/result":                                                                                          {owned: "[\"refused\"]"},
		"promotion-fixture.schema.json/properties/expect/properties/result":                                                                                                  {owned: "[\"accepted\",\"refused\"]"},
		"promotion-log.schema.json/properties/binaries/items/properties/cgo_enabled":                                                                                         {owned: "[\"0\",\"1\"]"},
		"promotion-log.schema.json/properties/census_unknown/items/properties/profile":                                                                                       {owned: "[\"subject\",\"computation\"]"},
		"promotion-log.schema.json/properties/host/properties/arch":                                                                                                          {owned: "[\"arm64\"]"},
		"promotion-log.schema.json/properties/log_version":                                                                                                                   {owned: "[\"1\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/0/properties/passed_runs":                                                                                    {owned: "[25]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/0/properties/result":                                                                                         {owned: "[\"passed\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/0/properties/runs":                                                                                           {owned: "[25]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/1/properties/passed_runs":                                                                                    {owned: "[1]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/1/properties/result":                                                                                         {owned: "[\"passed\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/1/properties/runs":                                                                                           {owned: "[1]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/2/properties/result":                                                                                         {owned: "[\"failed\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/2/properties/runs":                                                                                           {owned: "[25]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/3/properties/passed_runs":                                                                                    {owned: "[0]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/3/properties/result":                                                                                         {owned: "[\"failed\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/3/properties/runs":                                                                                           {owned: "[1]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/4/properties/result":                                                                                         {owned: "[\"not_evaluated\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/4/properties/runs":                                                                                           {owned: "[25]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/5/properties/result":                                                                                         {owned: "[\"not_evaluated\"]"},
		"promotion-log.schema.json/properties/tests/items/oneOf/5/properties/runs":                                                                                           {owned: "[1]"},
		"record.schema.json/$defs/live/properties/approval/oneOf/1/properties/kind":                                                                                          {owned: "[\"digest\",\"interactive\"]"},
		"record.schema.json/$defs/live/properties/causes/items/properties/cause":                                                                                             {owned: "[\"real_home_changed\",\"remote_failed\",\"remote_refused\",\"derived_credential_refused\",\"remote_state_differs\",\"foreign_credential\",\"remote_slow\",\"calls_exceeded\",\"host_slow\",\"remote_data_changed\",\"empty_comparison\",\"exchange_bound\",\"recording_bound\",\"bypass\",\"record_key_unexplained\",\"unattributed_exchange\",\"relay_refused_request\",\"relay_fault\",\"not_recorded\",\"recording_unusable\",\"recorded_body_broken\",\"replay_diverged\",\"discovery_request\",\"stimulus_status\",\"fault_not_served\",\"fallback_unverifiable\",\"fallback_not_taken\",\"sync_ended\",\"store_not_read_alone\",\"listing_truncated\",\"record_floor\",\"budget_fits\",\"budget_diverged\",\"unbudgeted_error\",\"runs_not_comparable\",\"mcp_input_required\",\"mcp_server_ended\",\"key_short\",\"no_read_proof\",\"scan_bound\",\"rows_cut\",\"rows_unreadable\",\"zero_rows\",\"listing_incomplete\",\"no_credit_left\",\"placeholder_unfilled\",\"data_fit_in_read\",\"unbudgeted_truncated\",\"result_cut\",\"search_sample_empty\",\"canary_form_short\"]"},
		"record.schema.json/$defs/live/properties/summary/properties/behaviours/items/properties/behaviour":                                                                  {owned: "[\"response_handling\",\"sync\",\"mcp\",\"auth_and_errors\"]"},
		"record.schema.json/$defs/live/properties/summary/properties/cost_report/oneOf/1/properties/bypass_counted":                                                          {owned: "[false]"},
		"record.schema.json/$defs/live/properties/summary/properties/cost_report/oneOf/1/properties/calls/items/properties/target/oneOf/2/properties/engine":                 {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/$defs/live/properties/summary/properties/cost_report/oneOf/1/properties/overruns/items/properties/target/oneOf/2/properties/engine":              {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/$defs/live/properties/summary/properties/exchanges/items/properties/class":                                                                       {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"record.schema.json/$defs/live/properties/summary/properties/families/items/properties/family":                                                                       {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\",\"exclusion\"]"},
		"record.schema.json/$defs/live/properties/summary/properties/refusals/items/properties/rule":                                                                         {owned: "[\"QL29\",\"QL34\",\"QL44\"]"},
		"record.schema.json/$defs/standing/oneOf/0/properties/standing":                                                                                                      {owned: "[\"named\"]"},
		"record.schema.json/$defs/standing/oneOf/1/properties/standing":                                                                                                      {owned: "[\"flagged\"]"},
		"record.schema.json/$defs/standing/properties/binary_commit/oneOf/1":                                                                                                 {owned: "[\"unknown\"]"},
		"record.schema.json/$defs/standing/properties/cause/oneOf/0":                                                                                                         {owned: "[\"not_macos\",\"profile_rejected\",\"nested_sandbox\",\"not_applied\",\"self_test_architecture\",\"self_test_failed\",\"not_run\"]"},
		"record.schema.json/$defs/standing/properties/list/properties/format_version":                                                                                        {owned: "[\"1\"]"},
		"record.schema.json/$defs/standing/properties/promotions/items/properties/arch":                                                                                      {owned: "[\"arm64\"]"},
		"record.schema.json/$defs/standing/properties/standing":                                                                                                              {owned: "[\"named\",\"flagged\"]"},
		"record.schema.json/$defs/summary/properties/behaviours/items/properties/behaviour":                                                                                  {owned: "[\"response_handling\",\"sync\",\"mcp\",\"auth_and_errors\"]"},
		"record.schema.json/$defs/summary/properties/cost_report/oneOf/1/properties/bypass_counted":                                                                          {owned: "[false]"},
		"record.schema.json/$defs/summary/properties/cost_report/oneOf/1/properties/calls/items/properties/target/oneOf/2/properties/engine":                                 {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/$defs/summary/properties/cost_report/oneOf/1/properties/overruns/items/properties/target/oneOf/2/properties/engine":                              {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/$defs/summary/properties/exchanges/items/properties/class":                                                                                       {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"record.schema.json/$defs/summary/properties/families/items/properties/family":                                                                                       {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\",\"exclusion\"]"},
		"record.schema.json/$defs/summary/properties/refusals/items/properties/rule":                                                                                         {owned: "[\"QL29\",\"QL34\",\"QL44\"]"},
		"record.schema.json/$defs/target/oneOf/2/properties/engine":                                                                                                          {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/properties/exit_code":                                                                                                                            {owned: "[0,1,2,3,4,5,6,64,70]"},
		"record.schema.json/properties/live/oneOf/1/properties/approval/oneOf/1/properties/kind":                                                                             {owned: "[\"digest\",\"interactive\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/causes/items/properties/cause":                                                                                {owned: "[\"real_home_changed\",\"remote_failed\",\"remote_refused\",\"derived_credential_refused\",\"remote_state_differs\",\"foreign_credential\",\"remote_slow\",\"calls_exceeded\",\"host_slow\",\"remote_data_changed\",\"empty_comparison\",\"exchange_bound\",\"recording_bound\",\"bypass\",\"record_key_unexplained\",\"unattributed_exchange\",\"relay_refused_request\",\"relay_fault\",\"not_recorded\",\"recording_unusable\",\"recorded_body_broken\",\"replay_diverged\",\"discovery_request\",\"stimulus_status\",\"fault_not_served\",\"fallback_unverifiable\",\"fallback_not_taken\",\"sync_ended\",\"store_not_read_alone\",\"listing_truncated\",\"record_floor\",\"budget_fits\",\"budget_diverged\",\"unbudgeted_error\",\"runs_not_comparable\",\"mcp_input_required\",\"mcp_server_ended\",\"key_short\",\"no_read_proof\",\"scan_bound\",\"rows_cut\",\"rows_unreadable\",\"zero_rows\",\"listing_incomplete\",\"no_credit_left\",\"placeholder_unfilled\",\"data_fit_in_read\",\"unbudgeted_truncated\",\"result_cut\",\"search_sample_empty\",\"canary_form_short\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/behaviours/items/properties/behaviour":                                                     {owned: "[\"response_handling\",\"sync\",\"mcp\",\"auth_and_errors\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/cost_report/oneOf/1/properties/bypass_counted":                                             {owned: "[false]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/cost_report/oneOf/1/properties/calls/items/properties/target/oneOf/2/properties/engine":    {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/cost_report/oneOf/1/properties/overruns/items/properties/target/oneOf/2/properties/engine": {owned: "[\"enumeration\",\"identity_check\",\"server_start\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/exchanges/items/properties/class":                                                          {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/families/items/properties/family":                                                          {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\",\"exclusion\"]"},
		"record.schema.json/properties/live/oneOf/1/properties/summary/properties/refusals/items/properties/rule":                                                            {owned: "[\"QL29\",\"QL34\",\"QL44\"]"},
		"record.schema.json/properties/mode":                                                                                                                                 {owned: "[\"offline\",\"live\",\"replay\"]"},
		"record.schema.json/properties/next_actions/items/oneOf/0/properties/reason":                                                                                         {oracle: "judge-output.schema.json", site: "/properties/checks/items/properties/reason"},
		"record.schema.json/properties/next_actions/items/oneOf/1/properties/dimension":                                                                                      {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"record.schema.json/properties/next_actions/items/oneOf/1/properties/reason":                                                                                         {oracle: "judge-output.schema.json", site: "/properties/dimensions/items/properties/reason"},
		"record.schema.json/properties/record_version":                                                                                                                       {owned: "[\"" + kitpath.Version + "\"]"},
		"record.schema.json/properties/request":                                                                                                                              {oracle: "judge-input.schema.json", site: "/properties/request"},
		"record.schema.json/properties/scope/items":                                                                                                                          {oracle: "judge-output.schema.json", site: "/properties/scope/items"},
		"record.schema.json/properties/spec_version":                                                                                                                         {owned: "[\"" + kitpath.Version + "\"]"},
		"record.schema.json/properties/standing/oneOf/0/oneOf/0/properties/standing":                                                                                         {owned: "[\"named\"]"},
		"record.schema.json/properties/standing/oneOf/0/oneOf/1/properties/standing":                                                                                         {owned: "[\"flagged\"]"},
		"record.schema.json/properties/standing/oneOf/0/properties/binary_commit/oneOf/1":                                                                                    {owned: "[\"unknown\"]"},
		"record.schema.json/properties/standing/oneOf/0/properties/cause/oneOf/0":                                                                                            {owned: "[\"not_macos\",\"profile_rejected\",\"nested_sandbox\",\"not_applied\",\"self_test_architecture\",\"self_test_failed\",\"not_run\"]"},
		"record.schema.json/properties/standing/oneOf/0/properties/list/properties/format_version":                                                                           {owned: "[\"1\"]"},
		"record.schema.json/properties/standing/oneOf/0/properties/promotions/items/properties/arch":                                                                         {owned: "[\"arm64\"]"},
		"record.schema.json/properties/standing/oneOf/0/properties/standing":                                                                                                 {owned: "[\"named\",\"flagged\"]"},
		"record.schema.json/properties/standing/oneOf/1":                                                                                                                     {owned: "[\"none\"]"},
		"recording-set.schema.json/$defs/exchange/properties/class":                                                                                                          {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"recording-set.schema.json/$defs/exchange/properties/closed":                                                                                                         {owned: "[\"completed\",\"abandoned\",\"cut_by_engine\",\"failed\"]"},
		"recording-set.schema.json/$defs/exchange/properties/credentials/items/properties/state":                                                                             {owned: "[\"absent\",\"supplied\",\"canary_bad_key\",\"derived\",\"other\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/0/properties/kind":                                                                                    {owned: "[\"step\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/1/properties/family":                                                                                  {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/1/properties/kind":                                                                                    {owned: "[\"probe\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/2/properties/kind":                                                                                    {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/3/properties/kind":                                                                                    {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/3/properties/start/properties/kind":                                                                   {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/4/properties/kind":                                                                                    {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/$defs/exchange/properties/key/oneOf/4/properties/when":                                                                                    {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/$defs/exchange/properties/part":                                                                                                           {owned: "[\"exchange\"]"},
		"recording-set.schema.json/$defs/exchange/properties/request/properties/body_encoding":                                                                               {owned: "[\"utf8\",\"base64\",null]"},
		"recording-set.schema.json/$defs/exchange/properties/response/oneOf/1/properties/body_encoding":                                                                      {owned: "[\"utf8\",\"base64\",null]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/class":                                                                                                    {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/closed":                                                                                                   {owned: "[\"bound\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/credentials/items/properties/state":                                                                       {owned: "[\"absent\",\"supplied\",\"canary_bad_key\",\"derived\",\"other\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/0/properties/kind":                                                                              {owned: "[\"step\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/1/properties/family":                                                                            {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/1/properties/kind":                                                                              {owned: "[\"probe\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/2/properties/kind":                                                                              {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/3/properties/kind":                                                                              {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/3/properties/start/properties/kind":                                                             {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/4/properties/kind":                                                                              {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/key/oneOf/4/properties/when":                                                                              {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/part":                                                                                                     {owned: "[\"exchange\"]"},
		"recording-set.schema.json/$defs/exchange_bound/properties/request/properties/body_encoding":                                                                         {owned: "[\"utf8\",\"base64\",null]"},
		"recording-set.schema.json/$defs/facts/properties/part":                                                                                                              {owned: "[\"facts\"]"},
		"recording-set.schema.json/$defs/facts/properties/recording_version":                                                                                                 {owned: "[\"1\",\"2\"]"},
		"recording-set.schema.json/$defs/facts/properties/spec_version":                                                                                                      {owned: "[\"1.2\",\"1.3\",\"1.4\",\"1.5\"]"},
		"recording-set.schema.json/$defs/key/oneOf/0/properties/kind":                                                                                                        {owned: "[\"step\"]"},
		"recording-set.schema.json/$defs/key/oneOf/1/properties/family":                                                                                                      {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/$defs/key/oneOf/1/properties/kind":                                                                                                        {owned: "[\"probe\"]"},
		"recording-set.schema.json/$defs/key/oneOf/2/properties/kind":                                                                                                        {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/key/oneOf/3/properties/kind":                                                                                                        {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/$defs/key/oneOf/3/properties/start/properties/kind":                                                                                       {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/key/oneOf/4/properties/kind":                                                                                                        {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/$defs/key/oneOf/4/properties/when":                                                                                                        {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/$defs/outcomes/properties/outcomes/items/properties/outcome":                                                                              {owned: "[\"held\",\"not_held\",\"not_observed\"]"},
		"recording-set.schema.json/$defs/outcomes/properties/part":                                                                                                           {owned: "[\"outcomes\"]"},
		"recording-set.schema.json/$defs/refusal/allOf/0/if/properties/incomplete":                                                                                           {owned: "[true]"},
		"recording-set.schema.json/$defs/refusal/allOf/0/then/properties/rule":                                                                                               {owned: "[\"QL34\"]"},
		"recording-set.schema.json/$defs/refusal/allOf/1/then/properties/request/oneOf/1/properties/accept_encoding/properties/original":                                     {owned: "[null,\"pqlheader\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/0/properties/kind":                                                                             {owned: "[\"step\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/1/properties/family":                                                                           {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/1/properties/kind":                                                                             {owned: "[\"probe\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/2/properties/kind":                                                                             {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/3/properties/kind":                                                                             {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/3/properties/start/properties/kind":                                                            {owned: "[\"server_start\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/4/properties/kind":                                                                             {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/$defs/refusal/properties/key/oneOf/1/oneOf/4/properties/when":                                                                             {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/$defs/refusal/properties/part":                                                                                                            {owned: "[\"refusal\"]"},
		"recording-set.schema.json/$defs/refusal/properties/rule":                                                                                                            {owned: "[\"QL29\",\"QL34\",\"QL44\"]"},
		"recording-set.schema.json/$defs/server_start/properties/kind":                                                                                                       {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/0/properties/part":                                                                                                                  {owned: "[\"facts\"]"},
		"recording-set.schema.json/oneOf/0/properties/recording_version":                                                                                                     {owned: "[\"1\",\"2\"]"},
		"recording-set.schema.json/oneOf/0/properties/spec_version":                                                                                                          {owned: "[\"1.2\",\"1.3\",\"1.4\",\"1.5\"]"},
		"recording-set.schema.json/oneOf/1/properties/class":                                                                                                                 {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"recording-set.schema.json/oneOf/1/properties/closed":                                                                                                                {owned: "[\"completed\",\"abandoned\",\"cut_by_engine\",\"failed\"]"},
		"recording-set.schema.json/oneOf/1/properties/credentials/items/properties/state":                                                                                    {owned: "[\"absent\",\"supplied\",\"canary_bad_key\",\"derived\",\"other\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/0/properties/kind":                                                                                           {owned: "[\"step\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/1/properties/family":                                                                                         {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/1/properties/kind":                                                                                           {owned: "[\"probe\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/2/properties/kind":                                                                                           {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/3/properties/kind":                                                                                           {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/3/properties/start/properties/kind":                                                                          {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/4/properties/kind":                                                                                           {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/oneOf/1/properties/key/oneOf/4/properties/when":                                                                                           {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/oneOf/1/properties/part":                                                                                                                  {owned: "[\"exchange\"]"},
		"recording-set.schema.json/oneOf/1/properties/request/properties/body_encoding":                                                                                      {owned: "[\"utf8\",\"base64\",null]"},
		"recording-set.schema.json/oneOf/1/properties/response/oneOf/1/properties/body_encoding":                                                                             {owned: "[\"utf8\",\"base64\",null]"},
		"recording-set.schema.json/oneOf/2/allOf/0/if/properties/incomplete":                                                                                                 {owned: "[true]"},
		"recording-set.schema.json/oneOf/2/allOf/0/then/properties/rule":                                                                                                     {owned: "[\"QL34\"]"},
		"recording-set.schema.json/oneOf/2/allOf/1/then/properties/request/oneOf/1/properties/accept_encoding/properties/original":                                           {owned: "[null,\"pqlheader\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/0/properties/kind":                                                                                   {owned: "[\"step\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/1/properties/family":                                                                                 {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/1/properties/kind":                                                                                   {owned: "[\"probe\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/2/properties/kind":                                                                                   {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/3/properties/kind":                                                                                   {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/3/properties/start/properties/kind":                                                                  {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/4/properties/kind":                                                                                   {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/oneOf/2/properties/key/oneOf/1/oneOf/4/properties/when":                                                                                   {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/oneOf/2/properties/part":                                                                                                                  {owned: "[\"refusal\"]"},
		"recording-set.schema.json/oneOf/2/properties/rule":                                                                                                                  {owned: "[\"QL29\",\"QL34\",\"QL44\"]"},
		"recording-set.schema.json/oneOf/3/properties/outcomes/items/properties/outcome":                                                                                     {owned: "[\"held\",\"not_held\",\"not_observed\"]"},
		"recording-set.schema.json/oneOf/3/properties/part":                                                                                                                  {owned: "[\"outcomes\"]"},
		"recording-set.schema.json/oneOf/4/properties/class":                                                                                                                 {owned: "[\"injected\",\"unmatched\",\"foreign\",\"remote-failed\",\"remote-refused\",\"answered\"]"},
		"recording-set.schema.json/oneOf/4/properties/closed":                                                                                                                {owned: "[\"bound\"]"},
		"recording-set.schema.json/oneOf/4/properties/credentials/items/properties/state":                                                                                    {owned: "[\"absent\",\"supplied\",\"canary_bad_key\",\"derived\",\"other\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/0/properties/kind":                                                                                           {owned: "[\"step\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/1/properties/family":                                                                                         {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/1/properties/kind":                                                                                           {owned: "[\"probe\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/2/properties/kind":                                                                                           {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/3/properties/kind":                                                                                           {owned: "[\"tool_call\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/3/properties/start/properties/kind":                                                                          {owned: "[\"server_start\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/4/properties/kind":                                                                                           {owned: "[\"enumeration\"]"},
		"recording-set.schema.json/oneOf/4/properties/key/oneOf/4/properties/when":                                                                                           {owned: "[\"before\",\"after\"]"},
		"recording-set.schema.json/oneOf/4/properties/part":                                                                                                                  {owned: "[\"exchange\"]"},
		"recording-set.schema.json/oneOf/4/properties/request/properties/body_encoding":                                                                                      {owned: "[\"utf8\",\"base64\",null]"},
		"stated-plan.schema.json/properties/mode":                                                                                                                            {owned: "[\"live\"]"},
		"stated-plan.schema.json/properties/notices/items":                                                                                                                   {owned: "[\"discovery_no_upstream\",\"stop_other_users\",\"canary_failed_login\",\"remote_writes\",\"steering_trials_spend\",\"steering_data_to_model\"]"},
		"stated-plan.schema.json/properties/plan_version":                                                                                                                    {owned: "[\"3\"]"},
		"stated-plan.schema.json/properties/request":                                                                                                                         {owned: "[\"grade\",\"anchor\"]"},
		"stated-plan.schema.json/properties/scope":                                                                                                                           {owned: "[[\"conformance\"],[\"conformance\",\"destructive\"],[\"conformance\",\"steering\"],[\"conformance\",\"destructive\",\"steering\"],[\"steering\"]]"},
		"stated-plan.schema.json/properties/worst_case/properties/calls":                                                                                                     {owned: "[65536]"},
		"subject-file.schema.json/$defs/check/properties/dimension":                                                                                                          {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/check/properties/predicate":                                                                                                          {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\"]"},
		"subject-file.schema.json/$defs/command/properties/class/oneOf/0":                                                                                                    {owned: "[\"safe\",\"destructive\"]"},
		"subject-file.schema.json/$defs/credential/if/properties/secret":                                                                                                     {owned: "[true]"},
		"subject-file.schema.json/$defs/credential/properties/form/oneOf/0/properties/alphabet":                                                                              {owned: "[\"alnum\",\"alnum-lower\",\"hex-lower\",\"hex-upper\",\"base64url\",\"base64\",\"printable\",\"digits\"]"},
		"subject-file.schema.json/$defs/dimension":                                                                                                                           {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/get_request/properties/method":                                                                                                       {owned: "[\"GET\"]"},
		"subject-file.schema.json/$defs/live/properties/commands/items/properties/fallback/items":                                                                            {owned: "[\"server_error\",\"rate_limit\"]"},
		"subject-file.schema.json/$defs/live/properties/commands/items/properties/network_down/oneOf/0":                                                                      {owned: "[\"fails\",\"store\"]"},
		"subject-file.schema.json/$defs/live/properties/commands/items/properties/remote_effect/oneOf/0":                                                                     {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/$defs/live/properties/commands/items/properties/remote_safe/oneOf/0":                                                                       {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/$defs/live/properties/credentials/items/if/properties/secret":                                                                              {owned: "[true]"},
		"subject-file.schema.json/$defs/live/properties/credentials/items/properties/form/oneOf/0/properties/alphabet":                                                       {owned: "[\"alnum\",\"alnum-lower\",\"hex-lower\",\"hex-upper\",\"base64url\",\"base64\",\"printable\",\"digits\"]"},
		"subject-file.schema.json/$defs/live/properties/key_file/oneOf/2/properties/form":                                                                                    {owned: "[\"plain\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/0":                                                                                                         {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/output_budget/oneOf/0":                                                                        {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/output_budget/oneOf/2/properties/signal/oneOf/0/properties/stream":                            {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/output_budget/oneOf/2/properties/unit":                                                        {owned: "[\"bytes\",\"items\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/revision":                                                                                     {owned: "[\"2026-07-28\",\"2025-11-25\",\"2025-06-18\",null]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/remote_effect/oneOf/0":                                                 {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/remote_safe/oneOf/0":                                                   {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/$defs/live/properties/modes/items/properties/modes/items":                                                                                  {owned: "[\"live\",\"replay\"]"},
		"subject-file.schema.json/$defs/live/properties/runbooks/items/properties/modes/items":                                                                               {owned: "[\"live\",\"replay\"]"},
		"subject-file.schema.json/$defs/live/properties/runbooks/items/properties/steps/items/properties/checks/items/properties/dimension":                                  {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/live/properties/runbooks/items/properties/steps/items/properties/checks/items/properties/predicate":                                  {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\",\"request_equals\",\"request_sequence\"]"},
		"subject-file.schema.json/$defs/live/properties/source_field/oneOf/0":                                                                                                {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/0":                                                                                                        {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/count/oneOf/0":                                                                               {owned: "[\"absent\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/enumeration/oneOf/1/properties/paging/oneOf/1":                                               {owned: "[\"unpaged\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/enumeration/oneOf/1/properties/request/properties/method":                                    {owned: "[\"GET\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/enumeration/oneOf/1/properties/seed_has_no_cursor":                                           {owned: "[true]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/list/properties/truncation/oneOf/1/oneOf/0/properties/stream":                                {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/requests/oneOf/0":                                                                            {owned: "[\"not_pinned\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/requests/oneOf/1/properties/paging/oneOf/1/properties/kind":                                  {owned: "[\"link\",\"cursor\",\"counter\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/search/oneOf/0":                                                                              {owned: "[\"absent\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/search/oneOf/1/properties/query/oneOf/1/properties/positional":                               {owned: "[true]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/search/oneOf/1/properties/truncation/oneOf/1/oneOf/0/properties/stream":                      {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/live/properties/sync/oneOf/2/properties/treatment/oneOf/0":                                                                           {owned: "[\"add_update\",\"remove_absent\"]"},
		"subject-file.schema.json/$defs/live_check/properties/dimension":                                                                                                     {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/live_check/properties/predicate":                                                                                                     {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\",\"request_equals\",\"request_sequence\"]"},
		"subject-file.schema.json/$defs/live_command/properties/fallback/items":                                                                                              {owned: "[\"server_error\",\"rate_limit\"]"},
		"subject-file.schema.json/$defs/live_command/properties/network_down/oneOf/0":                                                                                        {owned: "[\"fails\",\"store\"]"},
		"subject-file.schema.json/$defs/live_command/properties/remote_effect/oneOf/0":                                                                                       {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/$defs/live_command/properties/remote_safe/oneOf/0":                                                                                         {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/$defs/live_runbook/properties/modes/items":                                                                                                 {owned: "[\"live\",\"replay\"]"},
		"subject-file.schema.json/$defs/live_runbook/properties/steps/items/properties/checks/items/properties/dimension":                                                    {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/live_runbook/properties/steps/items/properties/checks/items/properties/predicate":                                                    {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\",\"request_equals\",\"request_sequence\"]"},
		"subject-file.schema.json/$defs/live_step/properties/checks/items/properties/dimension":                                                                              {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/live_step/properties/checks/items/properties/predicate":                                                                              {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\",\"request_equals\",\"request_sequence\"]"},
		"subject-file.schema.json/$defs/mcp/properties/output_budget/oneOf/0":                                                                                                {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/mcp/properties/output_budget/oneOf/2/properties/signal/oneOf/0/properties/stream":                                                    {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/mcp/properties/output_budget/oneOf/2/properties/unit":                                                                                {owned: "[\"bytes\",\"items\"]"},
		"subject-file.schema.json/$defs/mcp/properties/revision":                                                                                                             {owned: "[\"2026-07-28\",\"2025-11-25\",\"2025-06-18\",null]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/remote_effect/oneOf/0":                                                                         {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/remote_safe/oneOf/0":                                                                           {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/$defs/output_budget/properties/signal/oneOf/0/properties/stream":                                                                           {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/output_budget/properties/unit":                                                                                                       {owned: "[\"bytes\",\"items\"]"},
		"subject-file.schema.json/$defs/paging/properties/kind":                                                                                                              {owned: "[\"link\",\"cursor\",\"counter\"]"},
		"subject-file.schema.json/$defs/request_sequence/properties/paging/oneOf/1/properties/kind":                                                                          {owned: "[\"link\",\"cursor\",\"counter\"]"},
		"subject-file.schema.json/$defs/runbook/properties/steps/items/properties/checks/items/properties/dimension":                                                         {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/runbook/properties/steps/items/properties/checks/items/properties/predicate":                                                         {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\"]"},
		"subject-file.schema.json/$defs/step/properties/checks/items/properties/dimension":                                                                                   {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/$defs/step/properties/checks/items/properties/predicate":                                                                                   {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\"]"},
		"subject-file.schema.json/$defs/sync/properties/count/oneOf/0":                                                                                                       {owned: "[\"absent\"]"},
		"subject-file.schema.json/$defs/sync/properties/enumeration/oneOf/1/properties/paging/oneOf/1":                                                                       {owned: "[\"unpaged\"]"},
		"subject-file.schema.json/$defs/sync/properties/enumeration/oneOf/1/properties/request/properties/method":                                                            {owned: "[\"GET\"]"},
		"subject-file.schema.json/$defs/sync/properties/enumeration/oneOf/1/properties/seed_has_no_cursor":                                                                   {owned: "[true]"},
		"subject-file.schema.json/$defs/sync/properties/list/properties/truncation/oneOf/1/oneOf/0/properties/stream":                                                        {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/sync/properties/requests/oneOf/0":                                                                                                    {owned: "[\"not_pinned\"]"},
		"subject-file.schema.json/$defs/sync/properties/requests/oneOf/1/properties/paging/oneOf/1/properties/kind":                                                          {owned: "[\"link\",\"cursor\",\"counter\"]"},
		"subject-file.schema.json/$defs/sync/properties/search/oneOf/0":                                                                                                      {owned: "[\"absent\"]"},
		"subject-file.schema.json/$defs/sync/properties/search/oneOf/1/properties/query/oneOf/1/properties/positional":                                                       {owned: "[true]"},
		"subject-file.schema.json/$defs/sync/properties/search/oneOf/1/properties/truncation/oneOf/1/oneOf/0/properties/stream":                                              {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/$defs/sync/properties/treatment/oneOf/0":                                                                                                   {owned: "[\"add_update\",\"remove_absent\"]"},
		"subject-file.schema.json/$defs/tool/properties/remote_effect/oneOf/0":                                                                                               {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/$defs/tool/properties/remote_safe/oneOf/0":                                                                                                 {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/$defs/truncation/oneOf/0/properties/stream":                                                                                                {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/if/properties/subject_file_version":                                                                                                        {owned: "[\"1.1\",\"1.2\",\"1.3\",\"1.4\"]"},
		"subject-file.schema.json/properties/commands/items/properties/class/oneOf/0":                                                                                        {owned: "[\"safe\",\"destructive\"]"},
		"subject-file.schema.json/properties/facts/properties/bounding/oneOf/0":                                                                                              {oracle: "judge-input.schema.json", site: "/properties/subject_facts/properties/bounding"},
		"subject-file.schema.json/properties/live/properties/commands/items/properties/fallback/items":                                                                       {owned: "[\"server_error\",\"rate_limit\"]"},
		"subject-file.schema.json/properties/live/properties/commands/items/properties/network_down/oneOf/0":                                                                 {owned: "[\"fails\",\"store\"]"},
		"subject-file.schema.json/properties/live/properties/commands/items/properties/remote_effect/oneOf/0":                                                                {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/properties/live/properties/commands/items/properties/remote_safe/oneOf/0":                                                                  {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/properties/live/properties/credentials/items/if/properties/secret":                                                                         {owned: "[true]"},
		"subject-file.schema.json/properties/live/properties/credentials/items/properties/form/oneOf/0/properties/alphabet":                                                  {owned: "[\"alnum\",\"alnum-lower\",\"hex-lower\",\"hex-upper\",\"base64url\",\"base64\",\"printable\",\"digits\"]"},
		"subject-file.schema.json/properties/live/properties/key_file/oneOf/2/properties/form":                                                                               {owned: "[\"plain\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/0":                                                                                                    {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/output_budget/oneOf/0":                                                                   {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/output_budget/oneOf/2/properties/signal/oneOf/0/properties/stream":                       {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/output_budget/oneOf/2/properties/unit":                                                   {owned: "[\"bytes\",\"items\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/revision":                                                                                {owned: "[\"2026-07-28\",\"2025-11-25\",\"2025-06-18\",null]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/remote_effect/oneOf/0":                                            {owned: "[\"none\",\"writes\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/remote_safe/oneOf/0":                                              {owned: "[true,false,\"once\",null]"},
		"subject-file.schema.json/properties/live/properties/modes/items/properties/modes/items":                                                                             {owned: "[\"live\",\"replay\"]"},
		"subject-file.schema.json/properties/live/properties/runbooks/items/properties/modes/items":                                                                          {owned: "[\"live\",\"replay\"]"},
		"subject-file.schema.json/properties/live/properties/runbooks/items/properties/steps/items/properties/checks/items/properties/dimension":                             {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/properties/live/properties/runbooks/items/properties/steps/items/properties/checks/items/properties/predicate":                             {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\",\"request_equals\",\"request_sequence\"]"},
		"subject-file.schema.json/properties/live/properties/source_field/oneOf/0":                                                                                           {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/0":                                                                                                   {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/count/oneOf/0":                                                                          {owned: "[\"absent\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/enumeration/oneOf/1/properties/paging/oneOf/1":                                          {owned: "[\"unpaged\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/enumeration/oneOf/1/properties/request/properties/method":                               {owned: "[\"GET\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/enumeration/oneOf/1/properties/seed_has_no_cursor":                                      {owned: "[true]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/list/properties/truncation/oneOf/1/oneOf/0/properties/stream":                           {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/requests/oneOf/0":                                                                       {owned: "[\"not_pinned\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/requests/oneOf/1/properties/paging/oneOf/1/properties/kind":                             {owned: "[\"link\",\"cursor\",\"counter\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/search/oneOf/0":                                                                         {owned: "[\"absent\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/search/oneOf/1/properties/query/oneOf/1/properties/positional":                          {owned: "[true]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/search/oneOf/1/properties/truncation/oneOf/1/oneOf/0/properties/stream":                 {owned: "[\"stdout\",\"stderr\"]"},
		"subject-file.schema.json/properties/live/properties/sync/oneOf/2/properties/treatment/oneOf/0":                                                                      {owned: "[\"add_update\",\"remove_absent\"]"},
		"subject-file.schema.json/properties/markers/items/properties/dimension":                                                                                             {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/properties/runbooks/items/properties/steps/items/properties/checks/items/properties/dimension":                                             {oracle: "judge-input.schema.json", site: "/properties/required/items/properties/dimension"},
		"subject-file.schema.json/properties/runbooks/items/properties/steps/items/properties/checks/items/properties/predicate":                                             {owned: "[\"exit_code\",\"stdout_equals\",\"stdout_json_equals\",\"stdout_contains\",\"stdout_not_contains\",\"stderr_contains\",\"stdout_bytes_at_most\",\"json_path_equals\",\"row_count\",\"stdout_empty\"]"},
		"subject-file.schema.json/properties/secret/oneOf/2/if/properties/kind":                                                                                              {owned: "[\"seeded_state\"]"},
		"subject-file.schema.json/properties/secret/oneOf/2/properties/kind":                                                                                                 {owned: "[\"credential\",\"seeded_state\"]"},
		"subject-file.schema.json/properties/subject_file_version":                                                                                                           {owned: "[\"1.0\",\"1.1\",\"1.2\",\"1.3\",\"1.4\"]"},
		"suite-manifest.schema.json/properties/budgets/items/properties/kind":                                                                                                {owned: "[\"scaled\",\"fixed\"]"},
		"suite-manifest.schema.json/properties/manifest_version":                                                                                                             {owned: "[\"1\"]"},
		"suite-manifest.schema.json/properties/tests/items/properties/runs":                                                                                                  {owned: "[1,25]"},
		// Collection 1.3 adds steering preimages, usage conditions, and scope members.
		"baseline.schema.json/properties/live_preimages/additionalProperties/oneOf/0/properties/scheme":                               {owned: "[\"pql-check-id-live-1\"]"},
		"baseline.schema.json/properties/live_preimages/additionalProperties/oneOf/0/properties/family":                               {owned: "[\"discovery\",\"bare\",\"byte_bound\",\"exit_codes\",\"store_unchanged\",\"determinism\",\"source_label\",\"error_path\",\"mcp\",\"sync\",\"key_leak\",\"exclusion\",null]"},
		"baseline.schema.json/properties/live_preimages/additionalProperties/oneOf/0/properties/probe":                                {owned: "[\"remote\",\"store\",\"key_unset\",\"canary_bad_key\",\"injected_429\",\"injected_5xx\",\"closed_port\",\"start\",\"listing\",\"call\",\"invalid\",\"recovers\",\"bounding\",\"forced_budget\",\"run\",\"list\",\"search\",\"nonsense\",\"count\",\"completeness\",\"enumeration\",\"hints\",\"gap\",null]"},
		"baseline.schema.json/properties/live_preimages/additionalProperties/oneOf/1/properties/scheme":                               {owned: "[\"pql-steering-prompt-1\"]"},
		"baseline.schema.json/if/properties/baseline_version":                                                                         {owned: "[\"1.2\",\"1.3\",\"1.4\",\"1.5\"]"},
		"baseline.schema.json/if/properties/spec_version":                                                                             {owned: "[\"1.2\",\"1.3\",\"1.4\",\"1.5\"]"},
		"baseline.schema.json/then/if/properties/baseline_version":                                                                    {owned: "[\"1.2\"]"},
		"baseline.schema.json/then/then/properties/spec_version":                                                                      {owned: "[\"1.2\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/if/properties/name":                         {owned: "[\"subject-lock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/then/properties/value":                      {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/0/if/properties/name":                 {owned: "[\"live-agent\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/0/then/properties/value":              {owned: "[\"none\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/1/if/properties/name":                 {owned: "[\"trial-timeout\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/1/then/properties/name":               {owned: "[\"trial-timeout\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/2/if/properties/name":                 {owned: "[\"clock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/if/properties/name":                         {owned: "[\"subject-lock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/then/properties/value":                      {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/0/if/properties/name":                 {owned: "[\"live-agent\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/0/then/properties/value":              {owned: "[\"none\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/1/if/properties/name":                 {owned: "[\"trial-timeout\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/1/then/properties/name":               {owned: "[\"trial-timeout\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/2/if/properties/name":                 {owned: "[\"clock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/if/properties/name":                         {owned: "[\"subject-lock\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/then/properties/value":                      {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/allOf/0/if/properties/name":                 {owned: "[\"live-agent\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/allOf/0/then/properties/value":              {owned: "[\"none\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/allOf/1/if/properties/name":                 {owned: "[\"trial-timeout\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/allOf/1/then/properties/name":               {owned: "[\"trial-timeout\"]"},
		"case.schema.json/properties/input/properties/live/oneOf/3/properties/seams/items/allOf/2/if/properties/name":                 {owned: "[\"clock\"]"},
		"case.schema.json/$defs/live/properties/seams/items/if/properties/name":                                                       {owned: "[\"subject-lock\"]"},
		"case.schema.json/$defs/live/properties/seams/items/then/properties/value":                                                    {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/$defs/live/properties/seams/items/allOf/0/if/properties/name":                                               {owned: "[\"live-agent\"]"},
		"case.schema.json/$defs/live/properties/seams/items/allOf/0/then/properties/value":                                            {owned: "[\"none\"]"},
		"case.schema.json/$defs/live/properties/seams/items/allOf/1/if/properties/name":                                               {owned: "[\"trial-timeout\"]"},
		"case.schema.json/$defs/live/properties/seams/items/allOf/1/then/properties/name":                                             {owned: "[\"trial-timeout\"]"},
		"case.schema.json/$defs/live/properties/seams/items/allOf/2/if/properties/name":                                               {owned: "[\"clock\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/if/properties/name":                                             {owned: "[\"subject-lock\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/then/properties/value":                                          {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/allOf/0/if/properties/name":                                     {owned: "[\"live-agent\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/allOf/0/then/properties/value":                                  {owned: "[\"none\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/allOf/1/if/properties/name":                                     {owned: "[\"trial-timeout\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/allOf/1/then/properties/name":                                   {owned: "[\"trial-timeout\"]"},
		"case.schema.json/$defs/live_plan_only/properties/seams/items/allOf/2/if/properties/name":                                     {owned: "[\"clock\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/if/properties/name":                                                 {owned: "[\"subject-lock\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/then/properties/value":                                              {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/allOf/0/if/properties/name":                                         {owned: "[\"live-agent\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/allOf/0/then/properties/value":                                      {owned: "[\"none\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/allOf/1/if/properties/name":                                         {owned: "[\"trial-timeout\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/allOf/1/then/properties/name":                                       {owned: "[\"trial-timeout\"]"},
		"case.schema.json/$defs/live_unset/properties/seams/items/allOf/2/if/properties/name":                                         {owned: "[\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/if/properties/name":            {owned: "[\"subject-lock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/then/properties/value":         {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/allOf/0/if/properties/name":    {owned: "[\"live-agent\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/allOf/0/then/properties/value": {owned: "[\"none\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/allOf/1/if/properties/name":    {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/allOf/1/then/properties/name":  {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/0/properties/seams/items/allOf/2/if/properties/name":    {owned: "[\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/if/properties/name":            {owned: "[\"subject-lock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/then/properties/value":         {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/0/if/properties/name":    {owned: "[\"live-agent\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/0/then/properties/value": {owned: "[\"none\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/1/if/properties/name":    {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/1/then/properties/name":  {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/1/properties/seams/items/allOf/2/if/properties/name":    {owned: "[\"clock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/if/properties/name":            {owned: "[\"subject-lock\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/then/properties/value":         {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/0/if/properties/name":    {owned: "[\"live-agent\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/0/then/properties/value": {owned: "[\"none\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/1/if/properties/name":    {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/1/then/properties/name":  {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/0/else/properties/input/properties/live/oneOf/2/properties/seams/items/allOf/2/if/properties/name":    {owned: "[\"clock\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/if/properties/name":                    {owned: "[\"subject-lock\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/then/properties/value":                 {owned: "[\"held\",\"stale\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/allOf/0/if/properties/name":            {owned: "[\"live-agent\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/allOf/0/then/properties/value":         {owned: "[\"none\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/allOf/1/if/properties/name":            {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/allOf/1/then/properties/name":          {owned: "[\"trial-timeout\"]"},
		"case.schema.json/allOf/1/then/properties/input/properties/live/properties/seams/items/allOf/2/if/properties/name":            {owned: "[\"clock\"]"},
		"record.schema.json/if/properties/scope/contains":                                                                             {owned: "[\"steering\"]"},
		"stated-plan.schema.json/if/properties/scope/contains":                                                                        {owned: "[\"steering\"]"},
		"subject-file.schema.json/allOf/0/if/properties/subject_file_version":                                                         {owned: "[\"1.2\",\"1.3\",\"1.4\"]"},

		"subject-file.schema.json/$defs/command/allOf/0/then/properties/class":                                                                                  {owned: "[\"destructive\"]"},
		"subject-file.schema.json/$defs/command/allOf/1/then/properties/class/not":                                                                              {owned: "[\"destructive\"]"},
		"subject-file.schema.json/$defs/command/properties/refusal/properties/confirm/properties/position":                                                      {owned: "[\"end\",\"after_words\"]"},
		"subject-file.schema.json/$defs/command/properties/rows/oneOf/0":                                                                                        {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/command/properties/rows/oneOf/1/properties/live/properties/format":                                                      {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/command/properties/rows/oneOf/1/properties/offline/properties/format":                                                   {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/command_rows/oneOf/0":                                                                                                   {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/command_rows/oneOf/1/properties/live/properties/format":                                                                 {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/command_rows/oneOf/1/properties/offline/properties/format":                                                              {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/live/properties/commands/items/then/properties/remote_effect":                                                           {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/allOf/0/if/properties/destructive":                                   {owned: "[true]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/allOf/0/then/properties/remote_effect":                               {owned: "[\"writes\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/0":                                             {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/if/properties/source":        {owned: "[\"structured\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/properties/format":           {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/properties/source":           {owned: "[\"text\",\"structured\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/then/properties/format":      {owned: "[\"json\"]"},
		"subject-file.schema.json/$defs/live/properties/mcp/oneOf/2/properties/tools/items/then/properties/remote_effect":                                       {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/live_command/then/properties/remote_effect":                                                                             {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/allOf/0/if/properties/destructive":                                                           {owned: "[true]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/allOf/0/then/properties/remote_effect":                                                       {owned: "[\"writes\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/rows/oneOf/0":                                                                     {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/rows/oneOf/1/properties/live/if/properties/source":                                {owned: "[\"structured\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/rows/oneOf/1/properties/live/properties/format":                                   {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/rows/oneOf/1/properties/live/properties/source":                                   {owned: "[\"text\",\"structured\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/properties/rows/oneOf/1/properties/live/then/properties/format":                              {owned: "[\"json\"]"},
		"subject-file.schema.json/$defs/mcp/properties/tools/items/then/properties/remote_effect":                                                               {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/refusal/properties/confirm/properties/position":                                                                         {owned: "[\"end\",\"after_words\"]"},
		"subject-file.schema.json/$defs/row_location/properties/format":                                                                                         {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/tool/allOf/0/if/properties/destructive":                                                                                 {owned: "[true]"},
		"subject-file.schema.json/$defs/tool/allOf/0/then/properties/remote_effect":                                                                             {owned: "[\"writes\"]"},
		"subject-file.schema.json/$defs/tool/properties/rows/oneOf/0":                                                                                           {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/tool/properties/rows/oneOf/1/properties/live/if/properties/source":                                                      {owned: "[\"structured\"]"},
		"subject-file.schema.json/$defs/tool/properties/rows/oneOf/1/properties/live/properties/format":                                                         {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/tool/properties/rows/oneOf/1/properties/live/properties/source":                                                         {owned: "[\"text\",\"structured\"]"},
		"subject-file.schema.json/$defs/tool/properties/rows/oneOf/1/properties/live/then/properties/format":                                                    {owned: "[\"json\"]"},
		"subject-file.schema.json/$defs/tool/then/properties/remote_effect":                                                                                     {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/tool_row_location/if/properties/source":                                                                                 {owned: "[\"structured\"]"},
		"subject-file.schema.json/$defs/tool_row_location/properties/format":                                                                                    {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/tool_row_location/properties/source":                                                                                    {owned: "[\"text\",\"structured\"]"},
		"subject-file.schema.json/$defs/tool_row_location/then/properties/format":                                                                               {owned: "[\"json\"]"},
		"subject-file.schema.json/$defs/tool_rows/oneOf/0":                                                                                                      {owned: "[\"none\"]"},
		"subject-file.schema.json/$defs/tool_rows/oneOf/1/properties/live/if/properties/source":                                                                 {owned: "[\"structured\"]"},
		"subject-file.schema.json/$defs/tool_rows/oneOf/1/properties/live/properties/format":                                                                    {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/$defs/tool_rows/oneOf/1/properties/live/properties/source":                                                                    {owned: "[\"text\",\"structured\"]"},
		"subject-file.schema.json/$defs/tool_rows/oneOf/1/properties/live/then/properties/format":                                                               {owned: "[\"json\"]"},
		"subject-file.schema.json/allOf/1/if/properties/subject_file_version":                                                                                   {owned: "[\"1.3\",\"1.4\"]"},
		"subject-file.schema.json/properties/commands/items/allOf/0/then/properties/class":                                                                      {owned: "[\"destructive\"]"},
		"subject-file.schema.json/properties/commands/items/allOf/1/then/properties/class/not":                                                                  {owned: "[\"destructive\"]"},
		"subject-file.schema.json/properties/commands/items/properties/refusal/properties/confirm/properties/position":                                          {owned: "[\"end\",\"after_words\"]"},
		"subject-file.schema.json/properties/commands/items/properties/rows/oneOf/0":                                                                            {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/commands/items/properties/rows/oneOf/1/properties/live/properties/format":                                          {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/properties/commands/items/properties/rows/oneOf/1/properties/offline/properties/format":                                       {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/properties/live/properties/commands/items/then/properties/remote_effect":                                                      {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/allOf/0/if/properties/destructive":                              {owned: "[true]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/allOf/0/then/properties/remote_effect":                          {owned: "[\"writes\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/0":                                        {owned: "[\"none\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/if/properties/source":   {owned: "[\"structured\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/properties/format":      {owned: "[\"json\",\"ndjson\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/properties/source":      {owned: "[\"text\",\"structured\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/properties/rows/oneOf/1/properties/live/then/properties/format": {owned: "[\"json\"]"},
		"subject-file.schema.json/properties/live/properties/mcp/oneOf/2/properties/tools/items/then/properties/remote_effect":                                  {owned: "[\"none\"]"},
	}
	for _, prefix := range []string{"record.schema.json/$defs/listed", "record.schema.json/properties/listed"} {
		for suffix, values := range map[string]string{
			// QE25 lists description names, unused stores, previews and QL70's masks.
			"/properties/rows/oneOf/1/properties/locations/items/properties/description":                          `["offline","live","store"]`,
			"/properties/rows/oneOf/1/properties/may_be_empty/items/properties/description":                       `["offline","live","store"]`,
			"/properties/rows/oneOf/1/properties/unused/items/properties/reason":                                  `["placeholder","excluded","out_of_scope","no_sync","no_store_label"]`,
			"/properties/refusals/oneOf/1/properties/checks/items/properties/kind":                                `["refusal","preview"]`,
			"/properties/masks/oneOf/1/properties/guarded/items/properties/live_outcome":                          `["held","not_held","not_observed","none"]`,
			"/properties/masks/oneOf/1/properties/marked/items/properties/live_outcome":                           `["held","not_held","not_observed","none"]`,
			"/properties/masks/oneOf/1/properties/marked/items/if/properties/live_outcome":                        `["not_held"]`,
			"/properties/masks/oneOf/1/properties/marked/items/properties/next_action":                            `["This check was also red in the live grade.","A response this check depends on holds a mask, which may be the cause. A live grade settles it."]`,
			"/properties/masks/oneOf/1/properties/marked/items/then/properties/next_action":                       `["This check was also red in the live grade."]`,
			"/properties/masks/oneOf/1/properties/marked/items/else/properties/next_action":                       `["A response this check depends on holds a mask, which may be the cause. A live grade settles it."]`,
			"/properties/probes/oneOf/1/properties/opt_outs/items/properties/probe":                               `["unknown_flag","long_argument"]`,
			"/properties/rows/oneOf/1/properties/locations/items/properties/counts/items/properties/rows/oneOf/1": `["cut","unreadable"]`,
			"/properties/hints/oneOf/1/properties/tools/items/properties/remote_effect":                           `["none","writes","placeholder"]`,
			"/properties/hints/oneOf/1/properties/tools/items/properties/read_only_hint":                          `[true,false,"missing","malformed"]`,
			"/properties/hints/oneOf/1/properties/tools/items/properties/destructive_hint":                        `[true,false,"missing","malformed"]`,
		} {
			policies[prefix+suffix] = policy{owned: values}
		}
	}
	for _, site := range []string{"case.schema.json/$defs/judge_expect/properties/causes/items/properties/cause", "case.schema.json/properties/expect/oneOf/0/properties/causes/items/properties/cause", "case.schema.json/then/properties/expect/oneOf/0/properties/causes/items/properties/cause"} {
		policies[site] = policy{owned: `["ordinary_run_failed","rejection_is_success","flag_check_not_held","stream_cut","change_not_detectable","home_not_inspected","read_back_missing","read_back_unusable","refusal_not_shown","preview_not_shown","flag_control_inconclusive","confirmation_not_shown","removal_not_shown","rows_cut","rows_unreadable","zero_rows"]`}
	}
	// Version pairing follows the contract's version section, QS1 and QT5.
	for site, values := range map[string]string{
		"baseline.schema.json/then/else/else/if/properties/baseline_version":  `["1.4"]`,
		"baseline.schema.json/then/else/else/then/properties/spec_version":    `["1.4"]`,
		"baseline.schema.json/then/else/else/else/properties/spec_version":    `["1.5"]`,
		"baseline.schema.json/allOf/1/if/properties/baseline_version":         `["1.2","1.3","1.4"]`,
		"behaviour.schema.json/allOf/1/if/properties/behaviour_version":       `["1.2"]`,
		"subject-file.schema.json/allOf/2/if/properties/subject_file_version": `["1.4"]`,
		"record.schema.json/allOf/0/if/properties/mode/not":                   `["replay"]`,
		"record.schema.json/allOf/1/if/properties/mode/not":                   `["offline"]`,
	} {
		policies[site] = policy{owned: values}
	}
	for _, prefix := range []string{"behaviour.schema.json/$defs/key", "behaviour.schema.json/properties/invocations/items/properties/key"} {
		policies[prefix+"/oneOf/0/allOf/3/not/properties/home"] = policy{owned: `["empty"]`}
	}
	for _, prefix := range []string{"recording-set.schema.json/$defs/facts", "recording-set.schema.json/oneOf/0"} {
		policies[prefix+"/if/properties/spec_version"] = policy{owned: `["1.5"]`}
		policies[prefix+"/then/properties/recording_version"] = policy{owned: `["2"]`}
		policies[prefix+"/else/properties/recording_version"] = policy{owned: `["1"]`}
	}
	// QL55's number spans have the ten digits specified by QL69.
	for _, prefix := range []string{
		"recording-set.schema.json/$defs/masks",
		"recording-set.schema.json/$defs/exchange/properties/masks",
		"recording-set.schema.json/$defs/exchange_bound/properties/masks/allOf/0",
		"recording-set.schema.json/oneOf/1/properties/masks",
		"recording-set.schema.json/oneOf/4/properties/masks/allOf/0",
	} {
		for _, member := range []string{"target", "request_headers", "request_body", "response_headers", "response_body", "location"} {
			policies[prefix+"/properties/"+member+"/items/then/properties/length"] = policy{owned: `[10]`}
		}
		policies[prefix+"/properties/location/items/properties/member"] = policy{owned: `["original","rewritten"]`}
	}
	// QS13: single records are JSON; store uses the same row description.
	for _, prefix := range []string{
		"subject-file.schema.json/$defs/command/properties/rows/oneOf/1",
		"subject-file.schema.json/$defs/command_rows/oneOf/1",
		"subject-file.schema.json/properties/commands/items/properties/rows/oneOf/1",
	} {
		for _, description := range []string{"offline", "live", "store"} {
			location := prefix + "/properties/" + description
			policies[location+"/properties/single_record"] = policy{owned: `[true]`}
			policies[location+"/then/properties/format"] = policy{owned: `["json"]`}
		}
		policies[prefix+"/properties/store/properties/format"] = policy{owned: `["json","ndjson"]`}
	}
	policies["subject-file.schema.json/$defs/row_location/properties/single_record"] = policy{owned: `[true]`}
	policies["subject-file.schema.json/$defs/row_location/then/properties/format"] = policy{owned: `["json"]`}
	judgeKit := offlineKit
	if schemaKit == currentKit {
		judgeKit = currentJudge
	}
	oracles := map[string]map[string][]any{}
	for _, name := range []string{"judge-input.schema.json", "judge-output.schema.json"} {
		var v any
		decode(t, read(t, filepath.Join(judgeKit, "schema", name)), &v)
		sites := map[string][]any{}
		enumSites(t, v, v, "", sites, nil)
		oracles[name] = sites
	}
	if schemaKit == currentKit {
		// Certification schemas remain checked above against their sealed folder.
		for key := range policies {
			for _, name := range []string{"named-list", "promotion-log", "promotion-fixture", "suite-manifest", "census-catalog"} {
				if strings.HasPrefix(key, name+".schema.json/") {
					delete(policies, key)
				}
			}
		}
		// Version 2.0 has no offline standing, so these places are gone.
		for _, key := range []string{
			"record.schema.json/properties/standing/oneOf/0/properties/promotions/items/properties/arch",
			"record.schema.json/properties/standing/oneOf/0/properties/standing",
			"json-report.schema.json/properties/standing/oneOf/0",
			"record.schema.json/properties/standing/oneOf/0/properties/cause/oneOf/0",
			"json-report.schema.json/properties/baseline_standing/oneOf/0",
			"record.schema.json/properties/standing/oneOf/0/properties/binary_commit/oneOf/1",
			"record.schema.json/properties/standing/oneOf/1",
			"record.schema.json/properties/standing/oneOf/0/oneOf/1/properties/standing",
			"record.schema.json/properties/standing/oneOf/0/properties/list/properties/format_version",
			"record.schema.json/properties/standing/oneOf/0/oneOf/0/properties/standing",
		} {
			delete(policies, key)
		}
		for key, value := range map[string]string{
			"subject-file.schema.json/properties/subject_file_version":                                                `["1.0","1.1","1.2","1.3","1.4","1.5"]`,
			"subject-file.schema.json/allOf/0/if/properties/subject_file_version":                                     `["1.2","1.3","1.4","1.5"]`,
			"subject-file.schema.json/allOf/1/if/properties/subject_file_version":                                     `["1.3","1.4","1.5"]`,
			"subject-file.schema.json/allOf/2/if/properties/subject_file_version":                                     `["1.4","1.5"]`,
			"subject-file.schema.json/else/if/properties/subject_file_version":                                        `["1.0"]`,
			"subject-file.schema.json/allOf/3/if/properties/subject_file_version":                                     `["1.5"]`,
			"subject-file.schema.json/$defs/command/properties/takes_arguments":                                       `[true]`,
			"case.schema.json/$defs/judge_expect_offline/properties/causes/items/properties/cause":                    `["remote_effect_unstated","real_home_changed","ordinary_run_failed","rejection_is_success","flag_check_not_held","stream_cut","change_not_detectable","home_not_inspected","read_back_missing","read_back_unusable","refusal_not_shown","preview_not_shown","flag_control_inconclusive","confirmation_not_shown","removal_not_shown","rows_cut","rows_unreadable","zero_rows"]`,
			"case.schema.json/$defs/judge_expect_offline/properties/exit_code":                                        `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/$defs/judge_expect_offline_ended/properties/exit_code":                                  `[70]`,
			"case.schema.json/$defs/judge_expect_offline_ended/properties/judge_exit_code":                            `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/$defs/judge_expect_offline_ended/properties/machine_facts":                              `[true]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/0/properties/causes/items/properties/cause":        `["remote_effect_unstated","real_home_changed","ordinary_run_failed","rejection_is_success","flag_check_not_held","stream_cut","change_not_detectable","home_not_inspected","read_back_missing","read_back_unusable","refusal_not_shown","preview_not_shown","flag_control_inconclusive","confirmation_not_shown","removal_not_shown","rows_cut","rows_unreadable","zero_rows"]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/0/properties/exit_code":                            `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/1/properties/exit_code":                            `[70]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/1/properties/judge_exit_code":                      `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/1/properties/machine_facts":                        `[true]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/2/properties/exit_code":                            `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/properties/expect/oneOf/3/properties/causes/items/properties/cause":                     `["remote_effect_unstated","real_home_changed","ordinary_run_failed","rejection_is_success","flag_check_not_held","stream_cut","change_not_detectable","home_not_inspected","read_back_missing","read_back_unusable","refusal_not_shown","preview_not_shown","flag_control_inconclusive","confirmation_not_shown","removal_not_shown","rows_cut","rows_unreadable","zero_rows"]`,
			"case.schema.json/properties/expect/oneOf/3/properties/exit_code":                                         `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/properties/expect/oneOf/4/properties/exit_code":                                         `[70]`,
			"case.schema.json/properties/expect/oneOf/4/properties/judge_exit_code":                                   `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/properties/expect/oneOf/4/properties/machine_facts":                                     `[true]`,
			"case.schema.json/then/properties/expect/oneOf/2/properties/causes/items/properties/cause":                `["remote_effect_unstated","real_home_changed","ordinary_run_failed","rejection_is_success","flag_check_not_held","stream_cut","change_not_detectable","home_not_inspected","read_back_missing","read_back_unusable","refusal_not_shown","preview_not_shown","flag_control_inconclusive","confirmation_not_shown","removal_not_shown","rows_cut","rows_unreadable","zero_rows"]`,
			"case.schema.json/then/properties/expect/oneOf/2/properties/exit_code":                                    `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/then/properties/expect/oneOf/3/properties/exit_code":                                    `[70]`,
			"case.schema.json/then/properties/expect/oneOf/3/properties/judge_exit_code":                              `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/then/properties/expect/oneOf/3/properties/machine_facts":                                `[true]`,
			"json-report.schema.json/allOf/0/if/properties/mode":                                                      `["live","replay"]`,
			"json-report.schema.json/allOf/1/if/properties/mode":                                                      `["offline"]`,
			"json-report.schema.json/allOf/1/then/properties/offline/properties/foreign_baseline":                     `[null,"baseline_confined","baseline_other_rules"]`,
			"json-report.schema.json/allOf/1/then/properties/offline/properties/unstated/items/properties/source":     `["declared","help"]`,
			"json-report.schema.json/allOf/1/then/properties/offline/properties/unstated_calls/items/properties/help": `["read","not_read","not_asked"]`,
			"json-report.schema.json/properties/baseline_standing":                                                    `["none",null]`,
			"json-report.schema.json/properties/offline/oneOf/1/properties/foreign_baseline":                          `[null,"baseline_confined","baseline_other_rules"]`,
			"json-report.schema.json/properties/offline/oneOf/1/properties/unstated/items/properties/source":          `["declared","help"]`,
			"json-report.schema.json/properties/offline/oneOf/1/properties/unstated_calls/items/properties/help":      `["read","not_read","not_asked"]`,
			"json-report.schema.json/properties/refusal/oneOf/1/properties/cause":                                     `["unknown_mode","mode_usage","live_declarations_missing","key_missing","credential_form_mismatch","baseline_set_gone","baseline_other_set","recording_unreadable","recording_location","identity_check","approval_declined","approval_missing","approval_mismatch","nonce_unknown","nonce_expired","nonce_consumed","copy_changed","real_home_unreadable","relay_unusable","relay_bind","steering_declarations_missing","subject_locked","steering_cap_missing","agent_policy_managed","agent_unavailable","model_unpriced","agent_script_unreadable","baseline_confined","baseline_other_rules"]`,
			"json-report.schema.json/properties/report_version":                                                       `["6"]`,
			"json-report.schema.json/properties/rules/oneOf/1/properties/reason":                                      `["unknown_commit","no_match",null]`,
			"json-report.schema.json/properties/standing":                                                             `["not_determined","none"]`,
			"record.schema.json/allOf/2/if/properties/mode":                                                           `["offline"]`,
			"record.schema.json/properties/record_version":                                                            `["2.0"]`,
			"record.schema.json/properties/rules/properties/reason":                                                   `["unknown_commit","no_match",null]`,
			"record.schema.json/properties/spec_version":                                                              `["2.0"]`,
			"record.schema.json/properties/standing":                                                                  `["none"]`,
			"record.schema.json/properties/unstated/items/properties/source":                                          `["declared","help"]`,
			"record.schema.json/properties/unstated_calls/items/properties/help":                                      `["read","not_read","not_asked"]`,
			"baseline.schema.json/properties/baseline_version":                                                        `["1.2","1.3","1.4","1.5","2.0"]`,
			"baseline.schema.json/properties/spec_version":                                                            `["1.2","1.3","1.4","1.5","2.0"]`,
			"baseline.schema.json/allOf/2/if/properties/baseline_version":                                             `["2.0"]`,
			"baseline.schema.json/allOf/2/if/properties/lane":                                                         `["offline"]`,
			"baseline.schema.json/allOf/3/oneOf/0/properties/baseline_version":                                        `["1.2"]`,
			"baseline.schema.json/allOf/3/oneOf/0/properties/spec_version":                                            `["1.2"]`,
			"baseline.schema.json/allOf/3/oneOf/1/properties/baseline_version":                                        `["1.3"]`,
			"baseline.schema.json/allOf/3/oneOf/1/properties/spec_version":                                            `["1.3"]`,
			"baseline.schema.json/allOf/3/oneOf/2/properties/baseline_version":                                        `["1.4"]`,
			"baseline.schema.json/allOf/3/oneOf/2/properties/spec_version":                                            `["1.4"]`,
			"baseline.schema.json/allOf/3/oneOf/3/properties/baseline_version":                                        `["1.5"]`,
			"baseline.schema.json/allOf/3/oneOf/3/properties/spec_version":                                            `["1.5"]`,
			"baseline.schema.json/allOf/3/oneOf/4/properties/baseline_version":                                        `["2.0"]`,
			"baseline.schema.json/allOf/3/oneOf/4/properties/spec_version":                                            `["2.0"]`,
			"recording-set.schema.json/$defs/facts/properties/spec_version":                                           `["1.2","1.3","1.4","1.5","2.0"]`,
			"recording-set.schema.json/oneOf/0/properties/spec_version":                                               `["1.2","1.3","1.4","1.5","2.0"]`,
			"recording-set.schema.json/$defs/facts/if/properties/spec_version":                                        `["1.5","2.0"]`,
			"recording-set.schema.json/oneOf/0/if/properties/spec_version":                                            `["1.5","2.0"]`,
			"subject-file.schema.json/properties/commands/items/properties/takes_arguments":                           `[true]`,
		} {
			policies[key] = policy{owned: value}
		}
	}
	if schemaKit == currentKit {
		// QT5 QT6: a 2.0 recording holds one run and nothing of the confinement,
		// and a case names no verifier and no host.
		for _, key := range []string{
			"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/if/properties/change",
			"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/if/properties/kind",
			"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/properties/change",
			"behaviour.schema.json/$defs/run/properties/home_changes/properties/changes/items/properties/kind",
			"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind",
			"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal",
			"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind",
			"behaviour.schema.json/$defs/run/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by",
			"behaviour.schema.json/allOf/0/if/properties/behaviour_version",
			"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/confined/items/allOf/0/if/properties/stdout/properties/cut",
			"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/confined/items/allOf/1/if/properties/stderr/properties/cut",
			"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/unconfined/then/allOf/0/if/properties/stdout/properties/cut",
			"behaviour.schema.json/allOf/0/then/properties/invocations/items/properties/unconfined/then/allOf/1/if/properties/stderr/properties/cut",
			"behaviour.schema.json/allOf/1/if/properties/behaviour_version",
			"behaviour.schema.json/if/properties/violating",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/0/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/1/if/properties/signal",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/1/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/end/oneOf/1/then/properties/by",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/if/properties/change",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/if/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/properties/change",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/home_changes/properties/changes/items/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/leak_scan/properties/leaks/items/properties/encoding",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/stderr/if/properties/cut",
			"behaviour.schema.json/properties/invocations/items/properties/confined/items/properties/stdout/if/properties/cut",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/0/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/1/if/properties/signal",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/1/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/end/oneOf/1/then/properties/by",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/if/properties/change",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/if/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/properties/change",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/home_changes/properties/changes/items/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/leak_scan/properties/leaks/items/properties/encoding",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/stderr/if/properties/cut",
			"behaviour.schema.json/properties/invocations/items/properties/unconfined/oneOf/0/properties/stdout/if/properties/cut",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/0/properties/kind",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/1/if/properties/signal",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/1/properties/kind",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/end/oneOf/1/then/properties/by",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/if/properties/change",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/if/properties/kind",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/properties/change",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/home_changes/properties/changes/items/properties/kind",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/leak_scan/properties/leaks/items/properties/encoding",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/0/properties/kind",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/if/properties/signal",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/properties/kind",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/planted/oneOf/1/properties/control_end/oneOf/0/oneOf/1/then/properties/by",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/stderr/if/properties/cut",
			"behaviour.schema.json/then/properties/invocations/items/else/properties/unconfined/properties/stdout/if/properties/cut",
			"case.schema.json/$defs/host/properties/confinement/oneOf/0/properties/applied",
			"case.schema.json/$defs/host/properties/confinement/oneOf/1/properties/applied",
			"case.schema.json/$defs/host/properties/home_inspection",
			"case.schema.json/$defs/host/properties/kill_attribution/items/properties/by",
			"case.schema.json/$defs/host/properties/known_fast",
			"case.schema.json/$defs/host/properties/private_copy",
			"case.schema.json/$defs/host/properties/read_calibration",
			"case.schema.json/$defs/host/properties/read_control",
			"case.schema.json/$defs/host/properties/self_test",
			"case.schema.json/$defs/host/properties/store_control",
			"case.schema.json/$defs/host/properties/system/properties/binary_commit/oneOf/1",
			"case.schema.json/$defs/host/properties/system/properties/kind",
			"case.schema.json/$defs/host/properties/variants/properties/computation/oneOf/0/properties/applied",
			"case.schema.json/$defs/host/properties/variants/properties/computation/oneOf/1/properties/applied",
			"case.schema.json/$defs/host/properties/variants/properties/subject/oneOf/0/properties/applied",
			"case.schema.json/$defs/host/properties/variants/properties/subject/oneOf/1/properties/applied",
			"case.schema.json/$defs/judge_expect_offline_ended/properties/exit_code",
			"case.schema.json/$defs/judge_expect_offline_ended/properties/judge_exit_code",
			"case.schema.json/$defs/judge_expect_offline_ended/properties/machine_facts",
			"case.schema.json/allOf/0/else/properties/input/properties/verifier",
			"case.schema.json/allOf/0/then/properties/expect/oneOf/1/properties/judge_exit_code",
			"case.schema.json/allOf/0/then/properties/expect/oneOf/1/properties/machine_facts",
			"case.schema.json/allOf/0/then/properties/expect/oneOf/2/properties/exit_code",
			"case.schema.json/allOf/0/then/properties/input/properties/verifier",
			"case.schema.json/properties/expect/oneOf/4/properties/exit_code",
			"case.schema.json/properties/expect/oneOf/4/properties/judge_exit_code",
			"case.schema.json/properties/expect/oneOf/4/properties/machine_facts",
			"case.schema.json/properties/input/if/properties/verifier",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/confinement/oneOf/0/properties/applied",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/confinement/oneOf/1/properties/applied",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/home_inspection",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/kill_attribution/items/properties/by",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/known_fast",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/private_copy",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/read_calibration",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/read_control",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/self_test",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/store_control",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/system/properties/binary_commit/oneOf/1",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/system/properties/kind",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/computation/oneOf/0/properties/applied",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/computation/oneOf/1/properties/applied",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/subject/oneOf/0/properties/applied",
			"case.schema.json/properties/input/properties/host/oneOf/0/properties/variants/properties/subject/oneOf/1/properties/applied",
			"case.schema.json/properties/input/properties/verifier",
			"case.schema.json/properties/input/then/properties/host/properties/confinement/oneOf/0/properties/applied",
			"case.schema.json/properties/input/then/properties/host/properties/confinement/oneOf/1/properties/applied",
			"case.schema.json/properties/input/then/properties/host/properties/home_inspection",
			"case.schema.json/properties/input/then/properties/host/properties/kill_attribution/items/properties/by",
			"case.schema.json/properties/input/then/properties/host/properties/known_fast",
			"case.schema.json/properties/input/then/properties/host/properties/private_copy",
			"case.schema.json/properties/input/then/properties/host/properties/read_calibration",
			"case.schema.json/properties/input/then/properties/host/properties/read_control",
			"case.schema.json/properties/input/then/properties/host/properties/self_test",
			"case.schema.json/properties/input/then/properties/host/properties/store_control",
			"case.schema.json/properties/input/then/properties/host/properties/system/properties/binary_commit/oneOf/1",
			"case.schema.json/properties/input/then/properties/host/properties/system/properties/kind",
			"case.schema.json/properties/input/then/properties/host/properties/variants/properties/computation/oneOf/0/properties/applied",
			"case.schema.json/properties/input/then/properties/host/properties/variants/properties/computation/oneOf/1/properties/applied",
			"case.schema.json/properties/input/then/properties/host/properties/variants/properties/subject/oneOf/0/properties/applied",
			"case.schema.json/properties/input/then/properties/host/properties/variants/properties/subject/oneOf/1/properties/applied",
			"case.schema.json/then/properties/expect/oneOf/3/properties/exit_code",
			"case.schema.json/then/properties/expect/oneOf/3/properties/judge_exit_code",
			"case.schema.json/then/properties/expect/oneOf/3/properties/machine_facts",
		} {
			if _, ok := policies[key]; !ok {
				t.Errorf("no policy to retire: %s", key)
			}
			delete(policies, key)
		}
		for key, value := range map[string]string{
			"behaviour.schema.json/$defs/end/oneOf/1/then/properties/by":                                                                        `["budget","other"]`,
			"behaviour.schema.json/$defs/end/oneOf/2/properties/kind":                                                                           `["could_not_start"]`,
			"behaviour.schema.json/$defs/run/allOf/0/if/properties/end/properties/kind":                                                         `["could_not_start"]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stderr/properties/bytes":                                                   `[0]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stderr/properties/cut":                                                     `[false]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stderr/properties/head":                                                    `[""]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stderr/properties/kept":                                                    `[""]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stdout/properties/bytes":                                                   `[0]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stdout/properties/cut":                                                     `[false]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stdout/properties/head":                                                    `[""]`,
			"behaviour.schema.json/$defs/run/allOf/0/then/properties/stdout/properties/kept":                                                    `[""]`,
			"behaviour.schema.json/$defs/run/properties/end/oneOf/1/then/properties/by":                                                         `["budget","other"]`,
			"behaviour.schema.json/$defs/run/properties/end/oneOf/2/properties/kind":                                                            `["could_not_start"]`,
			"behaviour.schema.json/$defs/run/properties/home_changes/items/if/properties/change":                                                `["created","modified"]`,
			"behaviour.schema.json/$defs/run/properties/home_changes/items/if/properties/kind":                                                  `["file"]`,
			"behaviour.schema.json/$defs/run/properties/home_changes/items/properties/change":                                                   `["created","modified","removed"]`,
			"behaviour.schema.json/$defs/run/properties/home_changes/items/properties/kind":                                                     `["file","directory","link","special"]`,
			"behaviour.schema.json/properties/behaviour_version":                                                                                `["2.0"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/if/properties/end/properties/kind":                       `["could_not_start"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stderr/properties/bytes":                 `[0]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stderr/properties/cut":                   `[false]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stderr/properties/head":                  `[""]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stderr/properties/kept":                  `[""]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stdout/properties/bytes":                 `[0]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stdout/properties/cut":                   `[false]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stdout/properties/head":                  `[""]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/allOf/0/then/properties/stdout/properties/kept":                  `[""]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/end/oneOf/0/properties/kind":                          `["exit"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/end/oneOf/1/if/properties/signal":                     `["SIGKILL"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/end/oneOf/1/properties/kind":                          `["signal"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/end/oneOf/1/then/properties/by":                       `["budget","other"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/end/oneOf/2/properties/kind":                          `["could_not_start"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/home_changes/items/if/properties/change":              `["created","modified"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/home_changes/items/if/properties/kind":                `["file"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/home_changes/items/properties/change":                 `["created","modified","removed"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/home_changes/items/properties/kind":                   `["file","directory","link","special"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/leak_scan/properties/leaks/items/properties/encoding": `["plain","base64","base64-nopad","base64url","base64url-nopad","hex-lower","hex-upper","percent-upper","percent-lower"]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/stderr/if/properties/cut":                             `[false]`,
			"behaviour.schema.json/properties/invocations/items/properties/run/properties/stdout/if/properties/cut":                             `[false]`,
			"behaviour.schema.json/properties/system":                                                                                           `["linux","macos"]`,
			"case.schema.json/allOf/0/then/properties/expect/oneOf/1/properties/exit_code":                                                      `[0,1,2,3,4,5,6,64,70]`,
			"case.schema.json/properties/input/properties/approve":                                                                              `[false]`,
		} {
			policies[key] = policy{owned: value}
		}
	}
	files, err := filepath.Glob(filepath.Join(schemaKit, "schema", "*.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no schemas")
	}
	seen := map[string]bool{}
	for _, file := range files {
		var v any
		decode(t, read(t, file), &v)
		sites := map[string][]any{}
		enumSites(t, v, v, "", sites, nil)
		name := filepath.Base(file)
		for site, values := range sites {
			key := name + site
			seen[key] = true
			rule, ok := policies[key]
			if oracles[name] != nil {
				rule = policy{oracle: name, site: site}
				ok = true
			}
			if !ok {
				data, err := json.Marshal(values)
				if err != nil {
					t.Fatal(err)
				}
				t.Errorf("unmapped enum site %s: %s", key, data)
				continue
			}
			if rule.owned != "" {
				var expected []any
				decode(t, []byte(rule.owned), &expected)
				if !reflect.DeepEqual(values, expected) {
					data, err := json.Marshal(values)
					if err != nil {
						t.Fatal(err)
					}
					t.Errorf("%s kit-owned values differ: %s", key, data)
				}
				continue
			}
			expected := oracles[rule.oracle][rule.site]
			if len(expected) == 0 {
				t.Errorf("missing judge oracle %s %s", rule.oracle, rule.site)
			}
			for _, value := range values {
				if !slices.ContainsFunc(expected, func(want any) bool { return reflect.DeepEqual(want, value) }) {
					t.Errorf("%s enum value %v absent from judge schema site", key, value)
				}
			}
		}
	}
	for key := range policies {
		if !seen[key] {
			t.Errorf("enum policy path no longer resolves: %s", key)
		}
	}
}
func TestExampleRecords(t *testing.T) {
	var subject struct {
		Commands []struct {
			Words []string `json:"words"`
			Bound int      `json:"byte_bound"`
			Codes []int    `json:"exit_codes"`
		} `json:"commands"`
	}
	decode(t, read(t, filepath.Join(currentKit, "examples", "subject-file.json")), &subject)
	if len(subject.Commands) != 1 || !reflect.DeepEqual(subject.Commands[0].Words, []string{"list"}) || subject.Commands[0].Bound == 0 || len(subject.Commands[0].Codes) == 0 {
		t.Fatal("example must declare both probes on list")
	}

	files, err := filepath.Glob(filepath.Join(currentKit, "examples", "record-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no records")
	}
	steeringOnly := 0
	for _, file := range files {
		kitRun(t, strings.ReplaceAll(filepath.Base(file), ".", "_"), func(t *testing.T) {
			var record struct {
				Input    json.RawMessage `json:"judge_input"`
				Output   any             `json:"judge_output"`
				ExitCode int             `json:"exit_code"`
				Rejected bool            `json:"judge_rejected"`
			}
			decode(t, read(t, file), &record)
			output, code := judge.Judge(record.Input)
			var got map[string]any
			decode(t, output, &got)
			if record.Rejected != (got["outcome"] == "rejected") {
				t.Error("judge_rejected differs from judge outcome")
			}
			expectedCode := record.ExitCode
			if record.Rejected {
				expectedCode = 2
				if record.ExitCode != 70 {
					t.Errorf("rejected record exit code %d, want 70", record.ExitCode)
				}
			}
			if code != expectedCode {
				t.Errorf("exit code %d, record expects %d", code, expectedCode)
			}
			if !reflect.DeepEqual(got, record.Output) {
				t.Errorf("judge output differs from record")
			}
			var input struct {
				Required []struct {
					ID        string `json:"id"`
					Dimension string `json:"dimension"`
				} `json:"required"`
			}
			decode(t, record.Input, &input)
			ids := map[string]bool{}
			probes := map[string]string{}
			for _, check := range input.Required {
				if ids[check.ID] {
					t.Errorf("duplicate required id %q", check.ID)
				}
				ids[check.ID] = true
				probes[check.Dimension] = check.ID
			}
			var evidence struct {
				Evidence []struct {
					ID       string         `json:"check_id"`
					Expected map[string]any `json:"expected"`
				} `json:"evidence"`
			}
			decode(t, record.Input, &evidence)
			// A steering-only grade places no conformance check, so it has no probe to match.
			var scope struct {
				Scope []string `json:"scope"`
			}
			decode(t, record.Input, &scope)
			if reflect.DeepEqual(scope.Scope, []string{"steering"}) {
				if probes["bounding"] != "" || probes["execution"] != "" {
					t.Error("steering-only record requires a conformance probe")
				}
				steeringOnly++
				return
			}
			matched := map[string]bool{}
			for _, item := range evidence.Evidence {
				if item.ID == probes["bounding"] && item.Expected["bound"] == float64(subject.Commands[0].Bound) {
					matched["bounding"] = true
				}
				codes, err := json.Marshal(subject.Commands[0].Codes)
				if err != nil {
					t.Fatal(err)
				}
				var expectedCodes any
				decode(t, codes, &expectedCodes)
				if item.ID == probes["execution"] && reflect.DeepEqual(item.Expected["exit_codes"], expectedCodes) {
					matched["execution"] = true
				}
			}
			if !matched["bounding"] || !matched["execution"] {
				t.Error("required probes must have evidence matching list bounds and exit codes")
			}
			if probes["bounding"] == "" || probes["execution"] == "" || probes["bounding"] == probes["execution"] {
				t.Error("byte bound and exit codes require distinct ids")
			}
		})
	}
	if steeringOnly == len(files) {
		t.Error("no record example holds the conformance probes")
	}
}

func TestClockSeamInBothKits(t *testing.T) {
	for _, path := range []string{"../../" + kitpath.Current + "/schema/case.schema.json", "../../" + kitpath.Steering + "/schema/case.schema.json"} {
		var root any
		decode(t, read(t, path), &root)
		count := 0
		var visit func(any)
		visit = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				if values, ok := v["enum"].([]any); ok && slices.Contains(values, any("tls-root")) {
					count++
					if !slices.Contains(values, any("clock")) {
						t.Errorf("clock missing from seam enumeration in %s", path)
					}
				}
				for _, x := range v {
					visit(x)
				}
			case []any:
				for _, x := range v {
					visit(x)
				}
			}
		}
		visit(root)
		if count == 0 {
			t.Fatalf("no seam enumeration inspected in %s", path)
		}
	}
}
