package main

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// liveCredentialCanary draws inside the declared form and registers the value
// before it can be placed in the relay or an invocation's environment.
func liveCredentialCanary(form strictjson.Object, stream *record.Masker) (string, error) {
	prefix := liveString(form["prefix"])
	length := liveNumber(form["length"])
	if bounds := liveObject(form["length"]); bounds != nil {
		length = liveNumber(bounds["max"])
	}
	if form == nil {
		prefix = "pql-synthetic-"
		length = len(prefix) + 32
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
