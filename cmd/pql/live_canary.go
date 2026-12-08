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
