package recording

import (
	"fmt"
	"math/big"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// recordingSchema implements only the vocabulary used by the recording-set
// schema. Unknown assertion keywords fail closed; annotations are ignored.
func recordingSchema(root, schema strictjson.Object, value any) bool {
	if ref, ok := schema["$ref"].(string); ok {
		var node any = root
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			if object, ok := node.(strictjson.Object); ok {
				node = object[part]
			} else if array, ok := node.(strictjson.Array); ok {
				var i int
				if _, err := fmt.Sscan(part, &i); err != nil || i < 0 || i >= len(array) {
					return false
				}
				node = array[i]
			} else {
				return false
			}
		}
		object, ok := node.(strictjson.Object)
		if !ok || !recordingSchema(root, object, value) {
			return false
		}
	}
	for keyword, argument := range schema {
		switch keyword {
		case "$ref", "$schema", "$id", "$defs", "title", "description":
		case "type":
			matches := func(t any) bool {
				switch t {
				case "null":
					return value == nil
				case "object":
					_, ok := value.(strictjson.Object)
					return ok
				case "array":
					_, ok := value.(strictjson.Array)
					return ok
				case "string":
					_, ok := value.(string)
					return ok
				case "boolean":
					_, ok := value.(bool)
					return ok
				case "integer":
					n, ok := value.(strictjson.Number)
					if !ok {
						return false
					}
					normalized := strictjson.Normalize(n)
					if normalized == "0" {
						return true
					}
					_, exponent, _ := strings.Cut(normalized, "e")
					return !strings.HasPrefix(exponent, "-")
				}
				return false
			}
			if types, ok := argument.(strictjson.Array); ok {
				found := false
				for _, t := range types {
					found = found || matches(t)
				}
				if !found {
					return false
				}
			} else if !matches(argument) {
				return false
			}
		case "const":
			if !reflect.DeepEqual(value, argument) {
				return false
			}
		case "enum":
			found := false
			candidates, ok := argument.(strictjson.Array)
			if !ok {
				return false
			}
			for _, candidate := range candidates {
				found = found || reflect.DeepEqual(candidate, value)
			}
			if !found {
				return false
			}
		case "minimum", "maximum":
			if number, ok := value.(strictjson.Number); ok {
				bound, ok := argument.(strictjson.Number)
				if !ok {
					return false
				}
				c := compareRecordingNumbers(number, bound)
				if keyword == "minimum" && c < 0 || keyword == "maximum" && c > 0 {
					return false
				}
			}
		case "minLength", "maxLength", "minItems", "maxItems", "maxProperties":
			count := -1
			switch v := value.(type) {
			case string:
				if strings.HasSuffix(keyword, "Length") {
					count = utf8.RuneCountInString(v)
				}
			case strictjson.Array:
				if strings.HasSuffix(keyword, "Items") {
					count = len(v)
				}
			case strictjson.Object:
				if keyword == "maxProperties" {
					count = len(v)
				}
			}
			if count >= 0 {
				bound, ok := argument.(strictjson.Number)
				if !ok {
					return false
				}
				limit, ok := new(big.Rat).SetString(string(bound))
				if !ok {
					return false
				}
				cmp := new(big.Rat).SetInt64(int64(count)).Cmp(limit)
				if strings.HasPrefix(keyword, "min") && cmp < 0 || strings.HasPrefix(keyword, "max") && cmp > 0 {
					return false
				}
			}
		case "pattern":
			if s, ok := value.(string); ok {
				pattern, ok := argument.(string)
				if !ok {
					return false
				}
				expression := strings.ReplaceAll(pattern, `\u0000`, `\x{0000}`)
				expression = strings.ReplaceAll(expression, `\u001f`, `\x{001f}`)
				re, err := recordingRegexp(expression)
				if err != nil || !re.MatchString(s) {
					return false
				}
			}
		case "required":
			if object, ok := value.(strictjson.Object); ok {
				names, ok := argument.(strictjson.Array)
				if !ok {
					return false
				}
				for _, name := range names {
					n, ok := name.(string)
					if !ok {
						return false
					}
					if _, exists := object[n]; !exists {
						return false
					}
				}
			}
		case "additionalProperties":
			if argument == false {
				if object, ok := value.(strictjson.Object); ok {
					var properties strictjson.Object
					if found, ok := schema["properties"].(strictjson.Object); ok {
						properties = found
					}
					for name := range object {
						if _, exists := properties[name]; !exists {
							return false
						}
					}
				}
			}
		case "properties":
			if object, ok := value.(strictjson.Object); ok {
				properties, ok := argument.(strictjson.Object)
				if !ok {
					return false
				}
				for name, child := range properties {
					sub, ok := child.(strictjson.Object)
					if !ok {
						return false
					}
					if v, exists := object[name]; exists && !recordingSchema(root, sub, v) {
						return false
					}
				}
			}
		case "items":
			if array, ok := value.(strictjson.Array); ok {
				var prefix strictjson.Array
				if found, ok := schema["prefixItems"].(strictjson.Array); ok {
					prefix = found
				}
				sub, ok := argument.(strictjson.Object)
				if !ok {
					return false
				}
				for i := len(prefix); i < len(array); i++ {
					if !recordingSchema(root, sub, array[i]) {
						return false
					}
				}
			}
		case "prefixItems":
			if array, ok := value.(strictjson.Array); ok {
				children, ok := argument.(strictjson.Array)
				if !ok {
					return false
				}
				for i, child := range children {
					sub, ok := child.(strictjson.Object)
					if !ok {
						return false
					}
					if i < len(array) && !recordingSchema(root, sub, array[i]) {
						return false
					}
				}
			}
		case "oneOf":
			count := 0
			children, ok := argument.(strictjson.Array)
			if !ok {
				return false
			}
			for _, child := range children {
				sub, ok := child.(strictjson.Object)
				if !ok {
					return false
				}
				if recordingSchema(root, sub, value) {
					count++
				}
			}
			if count != 1 {
				return false
			}
		case "allOf":
			children, ok := argument.(strictjson.Array)
			if !ok {
				return false
			}
			for _, child := range children {
				sub, ok := child.(strictjson.Object)
				if !ok {
					return false
				}
				if !recordingSchema(root, sub, value) {
					return false
				}
			}
		case "if":
			condition, ok := argument.(strictjson.Object)
			if !ok {
				return false
			}
			if recordingSchema(root, condition, value) {
				if child, ok := schema["then"].(strictjson.Object); ok && !recordingSchema(root, child, value) {
					return false
				}
			} else if child, ok := schema["else"].(strictjson.Object); ok && !recordingSchema(root, child, value) {
				return false
			}
		case "then", "else":
		default:
			return false
		}
	}
	return true
}

var recordingRegexps sync.Map

func recordingRegexp(expression string) (*regexp.Regexp, error) {
	if cached, ok := recordingRegexps.Load(expression); ok {
		re, ok := cached.(*regexp.Regexp)
		if !ok {
			return nil, fmt.Errorf("invalid cached schema pattern")
		}
		return re, nil
	}
	re, err := regexp.Compile(expression)
	if err != nil {
		return nil, err
	}
	recordingRegexps.Store(expression, re)
	return re, nil
}

// compareRecordingNumbers compares normalized decimal coefficients and powers
// without expanding exponents into a potentially enormous rational integer.
func compareRecordingNumbers(a, b strictjson.Number) int {
	left, right := strictjson.Normalize(a), strictjson.Normalize(b)
	if left == right {
		return 0
	}
	sign := func(s string) int {
		if s == "0" {
			return 0
		}
		if strings.HasPrefix(s, "-") {
			return -1
		}
		return 1
	}
	ls, rs := sign(left), sign(right)
	if ls < rs {
		return -1
	}
	if ls > rs {
		return 1
	}
	ld, le, _ := strings.Cut(strings.TrimPrefix(left, "-"), "e")
	rd, re, _ := strings.Cut(strings.TrimPrefix(right, "-"), "e")
	lp, lok := new(big.Int).SetString(le, 10)
	rp, rok := new(big.Int).SetString(re, 10)
	if !lok || !rok {
		panic("invalid normalized recording number")
	}
	lp.Add(lp, big.NewInt(int64(len(ld))))
	rp.Add(rp, big.NewInt(int64(len(rd))))
	if cmp := lp.Cmp(rp); cmp != 0 {
		return ls * cmp
	}
	width := max(len(ld), len(rd))
	return ls * strings.Compare(ld+strings.Repeat("0", width-len(ld)), rd+strings.Repeat("0", width-len(rd)))
}
