package grade

import (
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func parseHost(version, build, arch string) (strictjson.Object, error) {
	fields := strictjson.Object{}
	for name, value := range map[string]string{"os_version": version, "os_build": build, "arch": arch} {
		if !utf8.ValidString(value) || utf8.RuneCountInString(value) > 32 {
			fields[name] = nil
		} else {
			fields[name] = value
		}
	}
	return fields, nil
}

func parseUname(release, version, machine string) (strictjson.Object, error) {
	fields := strings.Fields(version)
	build := ""
	if len(fields) > 0 {
		build = fields[0]
	}
	return parseHost(release, build, machine)
}

// ReadSystemFields reads each macOS fact independently; a failed or oversized
// read is unread, and never an engine fault (QR3).
func ReadSystemFields(read func(string) (string, error)) strictjson.Object {
	result := strictjson.Object{}
	for _, field := range []struct{ name, key string }{{"os_version", "kern.osproductversion"}, {"os_build", "kern.osversion"}, {"arch", "hw.machine"}} {
		value, err := read(field.key)
		if err != nil || !utf8.ValidString(value) || utf8.RuneCountInString(value) > 32 {
			result[field.name] = nil
		} else {
			result[field.name] = value
		}
	}
	return result
}

func nullableString(v any) *string {
	s, ok := v.(string)
	if !ok {
		return nil
	}
	return &s
}

// HostFromSystem transfers a validated QT4 snapshot without host queries.
func HostFromSystem(fields strictjson.Object) Host {
	kind := stringValue(fields["kind"])
	os := "other"
	if kind == "macos" {
		os = "darwin"
	}
	return Host{System: System{Kind: kind, OSVersion: nullableString(fields["os_version"]), OSBuild: nullableString(fields["os_build"]), Arch: nullableString(fields["arch"]), BinaryCommit: stringValue(fields["binary_commit"])}, OperatingSystem: os, ProductVersion: stringValue(fields["os_version"]), Build: stringValue(fields["os_build"]), Architecture: stringValue(fields["arch"])}
}

func (h Host) recordFields() strictjson.Object {
	value := func(v *string) any {
		if v == nil {
			return nil
		}
		return *v
	}
	return strictjson.Object{"os_version": value(h.OSVersion), "os_build": value(h.OSBuild), "arch": value(h.Arch)}
}

var readHostFields = hostFields

func readHost() (Host, error) { return readHostFor(runtime.GOOS) }

func readHostFor(goos string) (Host, error) {
	fields, err := readHostFields()
	if err != nil {
		return Host{}, err
	}
	fields["kind"] = "other"
	if goos != "darwin" {
		fields["os_version"], fields["os_build"], fields["arch"] = nil, nil, nil
	}
	if goos == "darwin" {
		fields["kind"] = "macos"
	}
	fields["binary_commit"] = "unknown"
	return HostFromSystem(fields), nil
}
