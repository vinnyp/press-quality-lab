package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestRefusalCommandBoundaries(t *testing.T) {
	for _, row := range []struct {
		name                 string
		words, args, confirm strictjson.Array
		position             string
		read, bare, accepted bool
	}{
		{name: "unconfirmed", words: strictjson.Array{"remove", "all"}, args: strictjson.Array{"all"}, confirm: strictjson.Array{"--yes"}, position: "after_words"},
		{name: "flag", words: strictjson.Array{"remove", "--pql-no-such-flag-7b3e"}},
		{name: "confirmed_end", words: strictjson.Array{"remove", "all", "yes"}, args: strictjson.Array{"all"}, confirm: strictjson.Array{"yes"}, position: "end"},
		{name: "confirmed_after_words", words: strictjson.Array{"remove", "yes", "all"}, args: strictjson.Array{"all"}, confirm: strictjson.Array{"yes"}, position: "after_words"},
		{name: "read", words: strictjson.Array{"read", "all"}, args: strictjson.Array{"all"}, read: true},
		{name: "bare_read", words: strictjson.Array{"read"}, args: strictjson.Array{"read"}, read: true, bare: true},
		{name: "first_letter", words: strictjson.Array{"remove", "all"}, args: strictjson.Array{"another"}, accepted: true},
		{name: "word_prefix", words: strictjson.Array{"remove", "all"}, args: strictjson.Array{"alligator"}, accepted: true},
		{name: "read_word_prefix", words: strictjson.Array{"read", "all"}, args: strictjson.Array{"alligator"}, read: true, accepted: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version13Fixture(t)
			r := v13Refusal()
			v13Command(s)["refusal"] = r
			extra := File{}
			for k, v := range v13Read(s) {
				extra[k] = v
			}
			extra["words"] = row.words
			s["commands"] = append(arr(s["commands"]), extra)
			if row.read {
				read := obj(r["read_back"])
				read["args"] = row.args
				if row.bare {
					bare := File{}
					for k, v := range v13Read(s) {
						bare[k] = v
					}
					bare["words"] = strictjson.Array{}
					s["commands"] = arr(s["commands"])[:2]
					s["commands"] = append(arr(s["commands"]), bare)
					read["words"] = strictjson.Array{}
				}
			} else {
				if row.args != nil {
					r["args"] = row.args
				}
				if row.confirm != nil {
					obj(r["confirm"])["args"] = row.confirm
					obj(r["confirm"])["position"] = row.position
				}
			}
			want := "QS6"
			if row.accepted {
				want = ""
			}
			checkFixture(t, s, want)
		})
	}
}
