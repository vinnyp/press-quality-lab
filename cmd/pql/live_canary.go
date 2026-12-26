package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// liveCredentialCanary draws inside the declared form and registers the value
// before it can be placed in the relay or an invocation's environment.
func liveCredentialCanary(form strictjson.Object, stream *record.Masker, env ...string) (string, error) {
	prefix := liveString(form["prefix"])
	length := liveNumber(form["length"])
	if bounds := liveObject(form["length"]); bounds != nil {
		length = liveNumber(bounds["max"])
	}
	if form == nil {
		if len(env) != 1 {
			return "", fmt.Errorf("null canary form requires env name")
		}
		value := "pql-synthetic-" + strings.ToLower(env[0])
		stream.AddCredential(value)
		return value, nil
	}
	alphabet := ""
	switch liveString(form["alphabet"]) {
	case "alnum":
		alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	case "alnum-lower":
		alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
	case "hex-lower":
		alphabet = "0123456789abcdef"
	case "hex-upper":
		alphabet = "0123456789ABCDEF"
	case "digits":
		alphabet = "0123456789"
	case "base64":
		alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	case "base64url":
		alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	case "printable", "":
		alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	default:
		return "", fmt.Errorf("invalid credential alphabet")
	}
	if length < utf8.RuneCountInString(prefix) {
		return "", fmt.Errorf("invalid credential form length")
	}
	value := prefix
	for remaining := length - utf8.RuneCountInString(prefix); remaining > 0; remaining-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return "", err
		}
		value += string(alphabet[n.Int64()])
	}
	stream.AddCredential(value)
	return value, nil
}

// uniqueLiveCanary rejects collisions with every supplied and previously drawn
// value. A bounded draw fails closed even for a form with no available value.
func uniqueLiveCanary(draw func() (string, error), used map[string]bool) (string, error) {
	for attempt := 0; attempt < 1024; attempt++ {
		value, err := draw()
		if err != nil {
			return "", err
		}
		if !used[value] {
			used[value] = true
			return value, nil
		}
	}
	return "", fmt.Errorf("credential canary values exhausted")
}

// drawLiveCanary applies distinctness only to forms with at least 64 random bits.
func drawLiveCanary(form strictjson.Object, draw func() (string, error), used map[string]bool) (string, error) {
	length := liveNumber(form["length"])
	if bounds := liveObject(form["length"]); bounds != nil {
		length = liveNumber(bounds["max"])
	}
	n := length - utf8.RuneCountInString(liveString(form["prefix"]))
	size := map[string]int64{"hex-lower": 16, "hex-upper": 16, "digits": 10, "alnum-lower": 36, "alnum": 62, "base64": 64, "base64url": 64, "printable": 64}[liveString(form["alphabet"])]
	if form == nil || n < 0 || size == 0 || new(big.Int).Exp(big.NewInt(size), big.NewInt(int64(n)), nil).BitLen() < 65 {
		value, err := draw()
		if err == nil {
			used[value] = true
		}
		return value, err
	}
	return uniqueLiveCanary(draw, used)
}

// drawReplayCanary applies QL57 before the existing distinctness policy.
func drawReplayCanary(form strictjson.Object, draw func() (string, error), used map[string]bool, masks map[string]bool) (string, error) {
	bad := func(value string) bool {
		digits := value != ""
		for _, c := range value {
			digits = digits && c >= '0' && c <= '9'
		}
		if digits && value[0] == '0' {
			return true
		}
		if len(value) >= 8 {
			for mask := range masks {
				if strings.Contains(value, mask) || strings.Contains(mask, value) {
					return true
				}
			}
		}
		return false
	}
	return drawLiveCanary(form, func() (string, error) {
		first, err := draw()
		if err != nil || !bad(first) {
			return first, err
		}
		prefix := liveString(form["prefix"])
		length := liveNumber(form["length"])
		if bounds := liveObject(form["length"]); bounds != nil {
			length = liveNumber(bounds["max"])
		}
		remaining := length - utf8.RuneCountInString(prefix)
		alphabet := canaryAlphabet(liveString(form["alphabet"]))
		// Search the declared form, pruning prefixes no suffix can repair. This
		// also handles a finite range whose usable alternatives are all used.
		digitsOnly := true
		for _, c := range alphabet {
			digitsOnly = digitsOnly && c >= '0' && c <= '9'
		}
		var available func(string, int) bool
		available = func(prefix string, remaining int) bool {
			if length >= 8 {
				for mask := range masks {
					if strings.Contains(prefix, mask) {
						return false
					}
				}
			}
			if digitsOnly && strings.HasPrefix(prefix, "0") {
				allDigits := true
				for _, c := range prefix {
					allDigits = allDigits && c >= '0' && c <= '9'
				}
				if allDigits {
					return false
				}
			}
			if remaining <= 0 {
				return !used[prefix] && !bad(prefix)
			}
			for _, c := range alphabet {
				if available(prefix+string(c), remaining-1) {
					return true
				}
			}
			return false
		}
		possible := form != nil && remaining > 0 && available(prefix, remaining)
		if !possible {
			return first, nil
		}
		for attempt := 0; attempt < 1024; attempt++ {
			value, e := draw()
			if e != nil {
				return "", e
			}
			if !bad(value) {
				return value, nil
			}
		}
		return "", fmt.Errorf("credential canary redraw exhausted")
	}, used)
}

func canaryAlphabet(name string) string {
	switch name {
	case "digits":
		return "0123456789"
	case "hex-lower":
		return "0123456789abcdef"
	case "hex-upper":
		return "0123456789ABCDEF"
	case "alnum":
		return "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	case "alnum-lower":
		return "0123456789abcdefghijklmnopqrstuvwxyz"
	case "base64":
		return "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	default:
		return "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	}
}
