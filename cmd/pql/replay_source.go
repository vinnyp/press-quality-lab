package main

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"reflect"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// buildReplayConfig never consults LiveBindings: every supplied value is a
// canary, including not-secret parts, irrespective of the caller's environment.
func buildReplayConfig(o commandOptions, p grade.Planned, stream *record.Masker, set *recording.ReplaySet) (relaywire.Config, livecapture.RelayStoreConfig, *recording.Replayer, error) {
	return buildReplayConfigWithCanary(o, p, stream, set, liveCredentialCanary)
}

func buildReplayConfigWithCanary(o commandOptions, p grade.Planned, stream *record.Masker, set *recording.ReplaySet, draw func(strictjson.Object, *record.Masker, ...string) (string, error)) (relaywire.Config, livecapture.RelayStoreConfig, *recording.Replayer, error) {
	if set == nil || set.Unusable != "" {
		return relaywire.Config{}, livecapture.RelayStoreConfig{}, nil, fmt.Errorf("recording unusable")
	}
	l := liveObject(p.Subject["live"])

	// Reuse the live location, response, stream and leak policies. Draw supplied
	// values first; all ordinals are fixed before the relay sees traffic.
	p.LiveBindings = map[string]string{}
	used := map[string]bool{}
	masks := set.NumberMasks()
	for _, v := range liveArray(l["credentials"]) {
		c := liveObject(v)
		name := liveString(c["env"])
		if name == "" {
			continue
		}
		form := liveObject(c["form"])
		value, err := drawReplayCanary(form, func() (string, error) { return draw(form, stream, name) }, used, masks)
		if err != nil {
			return relaywire.Config{}, livecapture.RelayStoreConfig{}, nil, err
		}
		p.LiveBindings[name] = value
	}
	filtered := make([]string, 0, len(o.Seams))
	for _, seam := range o.Seams {
		if !strings.HasPrefix(seam, "exchange-bound=") {
			filtered = append(filtered, seam)
		}
	}
	o.Seams = filtered
	cfg, store, err := buildLiveConfigPolicy(o, p, stream, func(form strictjson.Object, stream *record.Masker, env ...string) (string, error) {
		return drawReplayCanary(form, func() (string, error) { return draw(form, stream, env...) }, used, masks)
	}, true)
	if err != nil {
		return cfg, store, nil, err
	}
	cfg.Mode = "replay"
	credentials := make([]recording.ReplayCredential, 0, len(cfg.Credentials))
	for _, v := range liveArray(l["credentials"]) {
		declaration := liveObject(v)
		name := liveString(declaration["env"])
		if name == "" {
			credentials = append(credentials, recording.ReplayCredential{Placed: livemask.Credential{Secret: declaration["secret"] == true}})
			continue
		}
		for _, c := range cfg.Credentials {
			if c.Env != name {
				continue
			}
			credentials = append(credentials, recording.ReplayCredential{Env: c.Env, Query: func() string {
				if c.Location == "query" {
					return c.Name
				}
				return ""
			}(), Placed: livemask.Credential{Value: c.Values[0], Bad: c.BadValues, Secret: c.Secret, Prefix: c.Prefix, Alphabet: c.Alphabet}})
		}
	}
	for _, c := range cfg.Credentials {
		if c.Location == "header" {
			store.Response.Declared = append(store.Response.Declared, c.Name)
		}
	}
	replay, err := recording.NewReplayer(set, credentials, store.Response)
	if err != nil {
		return cfg, store, nil, err
	}
	for _, user := range cfg.Credentials {
		if user.PartOf != "" {
			for _, secret := range cfg.Credentials {
				if user.PartOf == secret.Env {
					replay.AddBasic(user.Values[0], append(append([]string{}, secret.Values...), secret.BadValues...)...)
				}
			}
		}
	}
	store.Playback = replay.Match
	store.DisableSetBound = true
	return cfg, store, replay, nil
}

// replayPolicy reads the request policy of the command or tool whose key was
// already placed by collection. A server start has none of its tools' policy.
func replayPolicy(key strictjson.Object, spec strictjson.Object, subject strictjson.Object, set *recording.ReplaySet) recording.ReplayInvocation {
	policy := recording.ReplayInvocation{Key: key}
	if key["kind"] == "server_start" {
		return policy
	}

	declaration := replayDeclaration(key, spec, subject)
	policy.Volatile = liveArray(liveObject(declaration["volatile"])["request"])

	writers := liveArray(set.Facts["per_grade"])
	for _, v := range writers {
		if value := liveString(liveObject(v)["value"]); value != "" {
			policy.PerGrade = append(policy.PerGrade, value)
		}
	}
	return policy
}

// replayBadKeysPlaced reads placement, so omitted arms draw no bad key.
func replayBadKeysPlaced(p grade.Planned) bool {
	for _, check := range p.Plan.Checks {
		for _, key := range check.Keys {
			if key["family"] == "error_path" && key["probe"] == "canary_bad_key" {
				return true
			}
		}
	}
	return false
}

func replayDeclaration(key, spec, subject strictjson.Object) strictjson.Object {
	l := liveObject(subject["live"])
	if key["kind"] == "tool_call" {
		for _, v := range liveArray(liveObject(l["mcp"])["tools"]) {
			d := liveObject(v)
			if d["name"] == key["tool"] {
				return d
			}
		}
		return nil
	}
	words := liveArray(liveObject(spec["invocation"])["words"])
	if len(words) == 0 {
		words = liveArray(key["words"])
	}
	var best strictjson.Object
	longest := -1
	for _, v := range liveArray(l["commands"]) {
		d := liveObject(v)
		prefix := liveArray(d["words"])
		if len(prefix) <= len(words) && len(prefix) > longest && reflect.DeepEqual(prefix, words[:len(prefix)]) {
			best = d
			longest = len(prefix)
		}
	}
	return best
}

// replayArguments pins a writer to its recorded value. A newly declared writer
// gets one fresh value for the replay, cached across its invocations.
func replayArguments(key, spec, subject strictjson.Object, set *recording.ReplaySet, values map[string]string) (strictjson.Array, strictjson.Object, error) {
	words := append(strictjson.Array{}, liveArray(key["words"])...)
	arguments := strictjson.Object{}
	for name, value := range liveObject(key["arguments"]) {
		arguments[name] = value
	}
	declaration := replayDeclaration(key, spec, subject)
	perGrade := liveObject(declaration["per_grade_arg"])
	if perGrade == nil {
		return words, arguments, nil
	}
	identity := strictjson.Object{"words": declaration["words"]}
	if key["kind"] == "tool_call" {
		identity = strictjson.Object{"tool": key["tool"]}
	}
	digest, err := jcs.Digest(identity)
	if err != nil {
		return nil, nil, err
	}
	value := values[digest]
	if value == "" {
		var exists bool
		value, exists = set.PerGrade(identity)
		if !exists {
			draw, err := liveToken()
			if err != nil {
				return nil, nil, err
			}
			value = "pql-" + draw
		}
		values[digest] = value
	}
	if flag := liveString(perGrade["flag"]); flag != "" {
		for i, word := range words {
			if word == flag+"={PER_GRADE}" {
				words[i] = flag + "=" + value
			}
		}
	}
	if argument := liveString(perGrade["argument"]); argument != "" {
		arguments[argument] = value
	}
	return words, arguments, nil
}

func replaySetRemoved(digest string) (bool, error) {
	parent, err := throwaway.RunParent()
	if err != nil {
		return false, err
	}
	return replaySetRemovedAt(parent, digest)
}

func replaySetRemovedAt(parent, digest string) (bool, error) {
	removed := false
	err := recording.VisitStarted(parent, func(s recording.Started) (bool, error) {
		if s.Digest == digest && digest != "" && s.Removed {
			removed = true
		}
		return false, nil
	}, true)
	return removed, err
}
