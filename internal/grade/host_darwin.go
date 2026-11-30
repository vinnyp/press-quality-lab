package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"golang.org/x/sys/unix"
)

func hostFields() (strictjson.Object, error) {
	return ReadSystemFields(func(key string) (string, error) { return unix.Sysctl(key) }), nil
}
