package grade

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"math/big"
	"strconv"
	"strings"
)

// CallCount is a relay observation attributed to one declared target.
type CallCount struct {
	Target strictjson.Object
	Calls  uint64
}

// CostReport applies QL28's declared prices without changing any evidence.
// Tools are the subject declarations, including prices zeroed in plan rows.
func CostReport(doc strictjson.Object, syncPrice string, tools strictjson.Array, observed []CallCount) (strictjson.Object, error) {
	calls, overruns := strictjson.Array{}, strictjson.Array{}
	total := uint64(0)
	cost := new(big.Rat)
	rows := append(strictjson.Array{}, subjectArray(doc["invocations"])...)
	serverPrice := "0"
	for _, v := range tools {
		r := subjectObject(v)
		if r["cost_per_call"] != nil {
			a, _ := new(big.Rat).SetString(stringValue(r["cost_per_call"]))
			b, _ := new(big.Rat).SetString(serverPrice)
			if a != nil && a.Cmp(b) > 0 {
				serverPrice = stringValue(r["cost_per_call"])
			}
		}
	}
	rows = append(rows,
		strictjson.Object{"target": strictjson.Object{"engine": "server_start"}, "max_calls": subjectObject(doc["server_starts"])["max_calls"], "cost_per_call": serverPrice},
		strictjson.Object{"target": strictjson.Object{"engine": "enumeration"}, "max_calls": subjectObject(doc["enumerations"])["max_pages"], "cost_per_call": syncPrice},
		strictjson.Object{"target": strictjson.Object{"engine": "identity_check"}, "cost_per_call": "0"})
	for _, observation := range observed {
		matched := false
		for _, v := range rows {
			if string(strictjson.Write(observation.Target)) == string(strictjson.Write(subjectObject(v)["target"])) {
				matched = true
				break
			}
		}
		if !matched {
			return nil, fmt.Errorf("unmatched cost target")
		}
	}
	for _, v := range rows {
		row := subjectObject(v)
		target := subjectObject(row["target"])
		n := uint64(0)
		for _, o := range observed {
			if string(strictjson.Write(o.Target)) == string(strictjson.Write(target)) {
				n += o.Calls
			}
		}
		if n == 0 {
			continue
		}
		price, ok := new(big.Rat).SetString(stringValue(row["cost_per_call"]))
		if !ok {
			price = new(big.Rat)
		}
		amount := new(big.Rat).Mul(price, new(big.Rat).SetInt(new(big.Int).SetUint64(n)))
		total += n
		cost.Add(cost, amount)
		calls = append(calls, strictjson.Object{"target": target, "calls": strictjson.Number(strconv.FormatUint(n, 10)), "cost": costDecimal(amount)})
		max, err := strconv.ParseUint(fmt.Sprint(row["max_calls"]), 10, 64)
		if err != nil {
			max = 0
		}
		if target["engine"] != "identity_check" && n > max {
			over := n - max
			overruns = append(overruns, strictjson.Object{"target": target, "calls_over": strictjson.Number(strconv.FormatUint(over, 10)), "cost_over": costDecimal(new(big.Rat).Mul(price, new(big.Rat).SetInt(new(big.Int).SetUint64(over))))})
		}
	}
	return strictjson.Object{"calls": calls, "overruns": overruns, "total_calls": strictjson.Number(strconv.FormatUint(total, 10)), "total_cost": costDecimal(cost), "bypass_counted": false}, nil
}

func costDecimal(v *big.Rat) string {
	// Prices are finite decimals; find the exact decimal scale of their product.
	d := new(big.Int).Set(v.Denom())
	two, five := big.NewInt(2), big.NewInt(5)
	scale := 0
	for _, p := range []*big.Int{two, five} {
		n := 0
		for new(big.Int).Mod(d, p).Sign() == 0 {
			d.Div(d, p)
			n++
		}
		if n > scale {
			scale = n
		}
	}
	text := v.FloatString(scale)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	return text
}
