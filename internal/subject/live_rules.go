package subject

import (
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func liveSemantic(s File, bad map[string]bool) {
	live := obj(s["live"])
	if live == nil {
		return
	}
	if value, ok := live["origin"].(string); ok && utf8.RuneCountInString(value) <= 300 && !liveOrigin(value) {
		bad["QL10"] = true
	}
	if value, ok := live["base_path"].(string); ok {
		if !strings.HasPrefix(value, "/") || strings.ContainsAny(value, "%\x00") {
			bad["QL10"] = true
		}
		if value != "/" {
			for _, segment := range strings.Split(strings.TrimPrefix(value, "/"), "/") {
				if segment == "" || segment == "." || segment == ".." {
					bad["QL10"] = true
				}
			}
		}
	}
	for _, value := range arr(live["config_paths"]) {
		if !HomePath(text(value)) {
			bad["QL18"] = true
		}
	}
	if source := obj(live["source_field"]); source != nil && !placeholder(source) && strictjson.EqualJSON(source["remote"], source["store"]) {
		bad["QL18"] = true
	}
	liveCredentials(s, live, bad)
	liveEnvironment(live, bad)
	for _, v := range arr(s["offline"]) {
		for name := range obj(obj(v)["env"]) {
			if liveReserved(name) {
				bad["QL21"] = true
			}
		}
	}
	for _, v := range arr(live["kept_headers"]) {
		h := text(v)
		for _, forbidden := range []string{"auth", "token", "key", "secret", "session", "signature", "cookie", "csrf"} {
			if strings.Contains(h, forbidden) {
				bad["QL18"] = true
			}
		}
		for _, forbidden := range []string{"cache-control", "content-encoding", "content-length", "content-type", "etag", "last-modified", "link", "location", "retry-after", "vary"} {
			if h == forbidden {
				bad["QL18"] = true
			}
		}
	}
	if file := obj(live["key_file"]); file != nil && !placeholder(file) {
		name := text(file["path"])
		if !HomePath(name) {
			bad["QL18"] = true
		}
		if store, ok := s["store"].(string); ok && (name == store || name == store+"-wal" || name == store+"-journal" || name == store+"-shm") {
			bad["QL47"] = true
		}
		for _, value := range arr(s["bookkeeping"]) {
			if insideHome(text(value), name) {
				bad["QL47"] = true
			}
		}
	}
	commands := map[string]bool{}
	for _, v := range arr(s["commands"]) {
		commands[key(obj(v)["words"])] = true
	}
	seen := map[string]bool{}
	totalParts, remote := 0, 0
	for _, v := range arr(live["commands"]) {
		c := obj(v)
		k := key(c["words"])
		if !commands[k] || seen[k] {
			bad["QL12"] = true
		}
		seen[k] = true
		liveEntry(c, false, bad)
		if c["calls"] != nil && c["must_not_run"] == nil {
			remote++
		}
		totalParts += liveParts(c, bad)
	}
	if remote > 128 {
		bad["QL20"] = true
	}
	mcp := obj(live["mcp"])
	if executable, ok := mcp["executable"].(string); ok && !HomePath(executable) {
		bad["QL13"] = true
	}
	rangeCalls(obj(mcp["calls_per_start"]), "QL13", bad)
	tools := map[string]strictjson.Object{}
	for _, v := range arr(mcp["tools"]) {
		c := obj(v)
		name := text(c["name"])
		if _, exists := tools[name]; exists {
			bad["QL12"] = true
		}
		tools[name] = c
		liveEntry(c, true, bad)
		totalParts += liveParts(c, bad)
	}
	if totalParts > 1024 {
		bad["QL20"] = true
	}
	budget := obj(mcp["output_budget"])
	if budget != nil && !placeholder(budget) {
		if tools[text(budget["tool"])] == nil {
			bad["QL48"] = true
		}
		if budget["unit"] == "items" && budget["items"] == nil {
			bad["QL48"] = true
		}
		name := text(obj(budget["setting"])["env"])
		_, declared := obj(live["env"])[name]
		collision := name != "" && (declared || name == text(obj(live["base_url"])["env"]) || name == text(live["store_env"]))
		for _, value := range arr(live["credentials"]) {
			collision = collision || name != "" && name == text(obj(value)["env"])
		}
		if liveReserved(name) || collision {
			bad["QL21"] = true
		}
	}
	personal := arr(live["personal_args"])
	for _, v := range arr(live["commands"]) {
		c := obj(v)
		personalTokens(personal, c["live_args"], bad)
		personalTokens(personal, c["store_only_args"], bad)
	}
	for _, c := range tools {
		personalMembers(personal, c["arguments"], bad)
		personalMembers(personal, c["invalid_arguments"], bad)
	}
	personalMembers(personal, budget["arguments"], bad)
	sync := obj(live["sync"])
	if sync != nil && !placeholder(sync) {
		if !commands[key(sync["command"])] {
			bad["QL52"] = true
		}
		for _, field := range []string{"list", "search", "count"} {
			c := obj(sync[field])
			if c == nil {
				continue
			}
			if !commands[key(c["words"])] {
				bad["QL52"] = true
			}
			personalTokens(personal, c["store_only_args"], bad)
		}
		if comp := obj(sync["seed_records"]); comp != nil {
			checkComputationRules(s, File{"expected": File{"computation": comp}}, nil, map[string]strictjson.Object{}, bad)
		}
		cmd := liveCommand(live, arr(sync["command"]))
		words := append(append(strictjson.Array{}, arr(sync["command"])...), arr(cmd["live_args"])...)
		if sync["end_marker"] != nil && cmd["end_marker"] != nil && !strictjson.EqualJSON(sync["end_marker"], cmd["end_marker"]) {
			bad["QL52"] = true
		}
		pagingRules(obj(sync["requests"]), words, cmd, EffectiveSyncMarker(live, sync), "QL52", bad)
		credentialPaging(obj(sync["requests"]), live, "QL52", bad)
	}
	liveBooks(s, live, tools, bad)
}

var originPattern = regexp.MustCompile(`^(https://([A-Za-z0-9.-]{1,253}|\[[0-9A-Fa-f:.]{2,45}\])(:[0-9]{1,5})?|http://(127\.0\.0\.1|\[::1\]):[0-9]{1,5})$`)
var numericHostPattern = regexp.MustCompile(`^[0-9.]+$`)

func liveOrigin(value string) bool {
	if !originPattern.MatchString(value) {
		return false
	}
	u, err := url.Parse(value)
	if err != nil {
		return false
	}
	host := u.Hostname()
	_, addressError := netip.ParseAddr(host)
	if strings.Contains(host, ":") && addressError != nil {
		return false
	}
	if numericHostPattern.MatchString(host) {
		if addressError != nil || len(strings.Split(host, ".")) != 4 {
			return false
		}
	}
	return true
}
func liveReserved(name string) bool {
	switch name {
	case "HOME", "TMPDIR", "PATH", "LANG", "LC_ALL", "TZ", "__CF_USER_TEXT_ENCODING", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "SSL_CERT_FILE", "SSL_CERT_DIR", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS", "GODEBUG", "GOFLAGS":
		return true
	}
	switch strings.ToLower(name) {
	case "http_proxy", "https_proxy", "all_proxy", "no_proxy":
		return true
	}
	return strings.HasPrefix(name, "LD_") || strings.HasPrefix(name, "DYLD_") || strings.HasPrefix(name, "PQL_")
}
func liveCredentials(s, live File, bad map[string]bool) {
	entries := arr(live["credentials"])
	seenNames := map[string]bool{}
	for _, value := range entries {
		c := obj(value)
		name := text(c["env"])
		if name != "" && !placeholder(c["env"]) {
			if liveReserved(name) || seenNames[name] {
				bad["QL11"] = true
			}
			seenNames[name] = true
			if _, exists := obj(live["env"])[name]; exists {
				bad["QL11"] = true
			}
			for _, v := range arr(s["offline"]) {
				if _, exists := obj(obj(v)["env"])[name]; exists {
					bad["QL11"] = true
				}
			}
		}
		if c["secret"] == true && c["form"] == nil {
			bad["QL11"] = true
		}
		f := obj(c["form"])
		if f != nil && !placeholder(f) {
			minimum := liveInteger(f["length"])
			if limits := obj(f["length"]); limits != nil {
				minimum = liveInteger(limits["min"])
				if minimum >= liveInteger(limits["max"]) {
					bad["QL20"] = true
				}
			}
			if utf8.RuneCountInString(text(f["prefix"])) <= 32 && minimum >= 1 && minimum <= 512 && minimum <= int64(utf8.RuneCountInString(text(f["prefix"]))) {
				bad["QL20"] = true
			}
		}
		if c["part_of"] != nil {
			found := false
			for _, other := range entries {
				d := obj(other)
				if strictjson.EqualJSON(d["env"], c["part_of"]) && d["secret"] == true {
					found = true
				}
			}
			if !found {
				bad["QL11"] = true
			}
		}
	}
	for i, value := range entries {
		c := obj(value)
		for _, other := range entries[:i] {
			d := obj(other)
			if sameLocation(obj(c["location"]), obj(d["location"])) && !basicPair(c, d) && !basicPair(d, c) {
				bad["QL11"] = true
			}
		}
	}
}
func sameLocation(a, b File) bool {
	for _, field := range []string{"header", "query", "cookie"} {
		x, y := text(a[field]), text(b[field])
		if x != "" && y != "" {
			if field == "header" {
				return strings.EqualFold(x, y)
			}
			return x == y
		}
	}
	return false
}
func basicPair(a, b File) bool {
	l := obj(a["location"])
	r := obj(b["location"])
	return a["secret"] == false && b["secret"] == true && strictjson.EqualJSON(a["part_of"], b["env"]) && strings.EqualFold(text(l["header"]), "Authorization") && l["scheme"] == "Basic" && r["scheme"] == "Basic"
}
func liveInteger(value any) int64 {
	n, ok := value.(strictjson.Number)
	if !ok {
		return -1
	}
	i, err := strconv.ParseInt(string(n), 10, 64)
	if err != nil {
		return -1
	}
	return i
}
func rangeCalls(c File, rule string, bad map[string]bool) {
	if c != nil && !placeholder(c) && liveInteger(c["min"]) > liveInteger(c["max"]) {
		bad[rule] = true
	}
}
func liveEntry(c File, _ bool, bad map[string]bool) {
	if c["remote_effect"] == "writes" && c["store_only_args"] != nil {
		bad["QL12"] = true
	}
	rangeCalls(obj(c["calls"]), "QL12", bad)
	if c["remote_effect"] == "none" && !placeholder(c["remote_safe"]) && c["remote_safe"] != nil || c["remote_effect"] == "writes" && c["remote_safe"] == nil {
		bad["QL12"] = true
	}
	if c["remote_effect"] == "none" && c["per_grade_arg"] != nil {
		bad["QL12"] = true
	}
}
func liveParts(c File, bad map[string]bool) int {
	v := obj(c["volatile"])
	count := len(arr(v["request"])) + len(arr(v["response"])) + len(arr(v["output"])) + len(arr(c["links"]))
	if count > 64 {
		bad["QL20"] = true
	}
	for _, part := range arr(v["output"]) {
		if expression, ok := obj(part)["pattern"].(string); ok {
			if len(expression) < 1 || len(expression) > 256 {
				bad["QL20"] = true
			}
			if _, err := regexp.Compile(expression); err != nil {
				bad["QL14"] = true
			}
		}
	}
	return count
}
func personalTokens(personal strictjson.Array, value any, bad map[string]bool) {
	for _, token := range arr(value) {
		s := strings.SplitN(text(token), "=", 2)[0]
		for _, forbidden := range personal {
			if text(token) == text(forbidden) || s == text(forbidden) {
				bad["QL18"] = true
			}
		}
	}
}
func personalMembers(personal strictjson.Array, value any, bad map[string]bool) {
	switch v := value.(type) {
	case strictjson.Object:
		for name, child := range v {
			for _, forbidden := range personal {
				if name == strings.TrimLeft(text(forbidden), "-") {
					bad["QL18"] = true
				}
			}
			personalMembers(personal, child, bad)
		}
	case strictjson.Array:
		for _, child := range v {
			personalMembers(personal, child, bad)
		}
	}
}
func liveCommand(live File, words strictjson.Array) File {
	var best File
	length := -1
	for _, v := range arr(live["commands"]) {
		c := obj(v)
		prefix := arr(c["words"])
		if (len(prefix) > 0 || len(words) == 0) && len(prefix) > length && len(prefix) <= len(words) && strictjson.EqualJSON(prefix, words[:len(prefix)]) {
			best = c
			length = len(prefix)
		}
	}
	return best
}
func pagingRules(sequence File, words strictjson.Array, command File, marker any, rule string, bad map[string]bool) {
	g := obj(sequence["paging"])
	if g == nil {
		return
	}
	switch g["kind"] {
	case "link":
		if g["part"] == nil || g["param"] != nil || g["step"] != nil {
			bad[rule] = true
		}
	case "cursor":
		if g["part"] == nil || g["param"] == nil || g["step"] != nil {
			bad[rule] = true
		}
	case "counter":
		if g["part"] != nil || g["param"] == nil || g["step"] == nil || g["limit"] == nil && obj(marker) == nil {
			bad[rule] = true
		}
	}
	listed := arr(sequence["requests"])
	if g["limit"] != nil && int64(len(listed)) > liveInteger(g["limit"]) {
		bad[rule] = true
	}
	if (g["kind"] == "cursor" || g["kind"] == "counter") && len(listed) > 0 {
		count := 0
		for _, value := range arr(obj(listed[len(listed)-1])["query"]) {
			pair := arr(value)
			if len(pair) == 2 && pair[0] == g["param"] {
				count++
				if g["kind"] == "counter" && !regexp.MustCompile(`^(0|[1-9][0-9]*)$`).MatchString(text(pair[1])) {
					bad[rule] = true
				}
			}
		}
		if count > 1 || g["kind"] == "counter" && count != 1 {
			bad[rule] = true
		}
	}
	if (g["limit"] == nil) != (g["limit_arg"] == nil) {
		bad[rule] = true
	}
	if g["limit"] != nil {
		flag := text(obj(g["limit_arg"])["flag"])
		n := strconv.FormatInt(liveInteger(g["limit"]), 10)
		found := false
		for i, w := range words {
			if text(w) == flag+"="+n || text(w) == flag && i+1 < len(words) && text(words[i+1]) == n {
				found = true
			}
		}
		if !found {
			bad[rule] = true
		}
	}
	for _, v := range arr(obj(command["volatile"])["request"]) {
		if g["param"] != nil && strictjson.EqualJSON(obj(v)["query"], g["param"]) {
			bad[rule] = true
		}
	}
}
func liveBooks(s, live File, tools map[string]strictjson.Object, bad map[string]bool) {
	names := map[string]bool{}
	offline := map[string]bool{}
	total := 0
	for _, v := range arr(s["runbooks"]) {
		b := obj(v)
		names[text(b["name"])] = true
		offline[text(b["name"])] = true
		for _, st := range arr(b["steps"]) {
			total += len(arr(obj(st)["checks"]))
		}
	}
	seenModes := map[string]bool{}
	for _, v := range arr(live["modes"]) {
		b := obj(v)
		n := text(b["runbook"])
		if !offline[n] || seenModes[n] {
			bad["QL16"] = true
		}
		seenModes[n] = true
		for _, book := range arr(s["runbooks"]) {
			if obj(book)["name"] != n {
				continue
			}
			for _, step := range arr(obj(book)["steps"]) {
				for _, check := range arr(obj(step)["checks"]) {
					for _, field := range []string{"expected", "precondition"} {
						if len(arr(obj(obj(obj(check)[field])["computation"])["captures"])) > 0 {
							bad["QL16"] = true
						}
					}
				}
			}
		}
	}
	for _, v := range arr(live["runbooks"]) {
		b := obj(v)
		n := text(b["name"])
		if names[n] {
			bad["QS10"] = true
		}
		names[n] = true
		previous := map[string]bool{}
		available := map[string]bool{}
		for _, v := range arr(b["steps"]) {
			st := obj(v)
			name := text(st["name"])
			if available[name] {
				bad["QS10"] = true
			}
			available[name] = true
			call := obj(st["call"])
			words := arr(call["words"])
			command := liveCommand(live, words)
			if call["tool"] != nil {
				command = tools[text(call["tool"])]
				if tools[text(call["tool"])] == nil && !placeholder(live["mcp"]) {
					bad["QL16"] = true
				}
			} else {
				declared := false
				for _, c := range arr(s["commands"]) {
					prefix := arr(obj(c)["words"])
					if (len(prefix) > 0 || len(words) == 0) && len(prefix) <= len(words) && strictjson.EqualJSON(prefix, words[:len(prefix)]) {
						declared = true
					}
				}
				if !declared && len(words) > 0 {
					bad["QS6"] = true
				}
			}
			computationsByArgs := map[string]strictjson.Object{}
			for _, v := range arr(st["checks"]) {
				total++
				c := obj(v)
				clean := File{}
				for k, v := range c {
					clean[k] = v
				}
				for _, field := range []string{"expected", "precondition"} {
					holder := obj(c[field])
					if comp := obj(holder["computation"]); comp != nil {
						h, cp := File{}, File{}
						for k, v := range holder {
							h[k] = v
						}
						for k, v := range comp {
							cp[k] = v
						}
						if len(arr(cp["captures"])) > 0 {
							bad["QL45"] = true
							cp["captures"] = strictjson.Array{}
						}
						h["computation"] = cp
						clean[field] = h
					}
				}
				checkComputationRules(s, clean, previous, computationsByArgs, bad)
				if call["tool"] != nil {
					codes := arr(c["exit_codes"])
					if c["predicate"] == "exit_code" {
						if value, literal := obj(c["expected"])["literal"]; literal {
							codes = append(append(strictjson.Array{}, codes...), value)
						}
					}
					for _, code := range codes {
						if !strictjson.EqualJSON(code, strictjson.Number("0")) && !strictjson.EqualJSON(code, strictjson.Number("1")) {
							bad["QL16"] = true
						}
					}
				}
				predicate := text(c["predicate"])
				if c["expects_truncation"] == true && c["dimension"] != "completeness-signaling" {
					bad["QL45"] = true
				}
				compared := arr(obj(c["compares"])["steps"])
				includesOwn := false
				for _, comparedName := range compared {
					includesOwn = includesOwn || comparedName == st["name"]
				}
				if len(compared) > 0 && !includesOwn && !idempotencyStoreComparison(live, b, st, c, tools) {
					bad["QL39"] = true
				}
				for _, name := range arr(obj(c["compares"])["steps"]) {
					if !available[text(name)] {
						bad["QL39"] = true
					}
				}
				for _, holder := range []File{obj(c["expected"]), obj(c["precondition"])} {
					if comp := obj(holder["computation"]); comp != nil {
						for _, read := range arr(comp["reads"]) {
							if !available[text(read)] {
								bad["QL16"] = true
							}
						}
					}
				}
				if predicate == "request_equals" || predicate == "request_sequence" {
					if c["compares"] != nil || c["expects_truncation"] == true {
						bad["QL46"] = true
					}
					literal, exists := obj(c["expected"])["literal"]
					tree := requestSequenceShape()
					if predicate == "request_equals" {
						tree = requestShape(false)
						tree.fields["position"] = integer(1, 65536)
					}
					if !exists || !tree.valid(literal) {
						bad["QL46"] = true
					}
					if predicate == "request_sequence" {
						pagingRules(obj(literal), words, command, command["end_marker"], "QL46", bad)
						credentialPaging(obj(literal), live, "QL46", bad)
					}
					if c["path"] != nil || c["precondition"] != nil {
						bad["QA9"] = true
					}
				} else {
					predicateRules(c, bad)
				}
			}
			previous[name] = true
		}
	}
	if total > 2048 {
		bad["QL20"] = true
	}
}

func liveEnvironment(live File, bad map[string]bool) {
	seen := map[string]bool{}
	add := func(value any) {
		name, ok := value.(string)
		if !ok {
			return
		}
		if seen[name] || liveReserved(name) {
			bad["QL21"] = true
		}
		seen[name] = true
	}
	add(obj(live["base_url"])["env"])
	add(live["store_env"])
	for name := range obj(live["env"]) {
		if liveReserved(name) {
			bad["QL18"] = true
		}
		add(name)
	}
	for _, value := range arr(live["credentials"]) {
		add(obj(value)["env"])
	}
}

func credentialPaging(sequence, live File, rule string, bad map[string]bool) {
	param := obj(sequence["paging"])["param"]
	if param == nil {
		return
	}
	for _, v := range arr(live["credentials"]) {
		if obj(obj(v)["location"])["query"] == param {
			bad[rule] = true
		}
	}
}

// The store route compares two applications of one local writer, then reads
// their result through a later subject command.
func idempotencyStoreComparison(live, book, step, check File, tools map[string]File) bool {
	if check["dimension"] != "idempotency" {
		return false
	}
	names := arr(obj(check["compares"])["steps"])
	if len(names) != 2 {
		return false
	}
	var calls []File
	for _, name := range names {
		for _, v := range arr(book["steps"]) {
			st := obj(v)
			if st["name"] == name {
				calls = append(calls, obj(st["call"]))
			}
		}
	}
	if len(calls) != 2 || !strictjson.EqualJSON(calls[0], calls[1]) {
		return false
	}
	declaration := liveCommand(live, arr(calls[0]["words"]))
	if calls[0]["tool"] != nil {
		declaration = tools[text(calls[0]["tool"])]
	}
	return declaration["local_writes"] == true
}
