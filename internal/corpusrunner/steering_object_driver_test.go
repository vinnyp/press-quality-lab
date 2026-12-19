//go:build scripted

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

// Object-valued edits change a private capture or the test helper's launch.
// The sealed capture and the reusable fake's source remain untouched.
func steeringObjectCapture(t *testing.T, capture string, edits []any) (string, []any) {
	t.Helper()
	var objects []any
	for _, edit := range edits {
		if object(edit) != nil {
			objects = append(objects, edit)
		}
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(capture)); err != nil {
		t.Fatal(err)
	}
	// corpus-inputs.md replays the stream; stderr is supplied by its explicit
	// stderr edit. The probe's metadata records its original launch warning.
	meta := u19Read(t, filepath.Join(dir, "meta.json"))
	meta["stderr"] = ""
	steeringWrite(t, filepath.Join(dir, "meta.json"), meta)
	raw, err := os.ReadFile(filepath.Join(dir, "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	helpers := []any{}
	for _, value := range objects {
		edit := object(value)
		for key := range edit {
			switch key {
			case "stream_events", "served_model", "helper_env", "hellos":
			default:
				t.Fatalf("unsupported driver object member %q", key)
			}
		}
		if events, ok := edit["stream_events"]; ok {
			var prefix []byte
			for _, event := range list(events) {
				line, err := json.Marshal(event)
				if err != nil {
					t.Fatal(err)
				}
				prefix = append(prefix, line...)
				prefix = append(prefix, '\n')
			}
			raw = append(prefix, raw...)
		}
		if model, ok := edit["served_model"]; ok {
			var changed []byte
			for _, line := range bytes.Split(bytes.TrimSuffix(raw, []byte{'\n'}), []byte{'\n'}) {
				doc := steeringJSON(line)
				if doc["type"] == "assistant" {
					object(doc["message"])["model"] = model
					line, err = json.Marshal(doc)
					if err != nil {
						t.Fatal(err)
					}
				}
				changed = append(changed, line...)
				changed = append(changed, '\n')
			}
			raw = changed
		}
		if edit["helper_env"] != nil || edit["hellos"] != nil {
			helpers = append(helpers, edit)
		}
	}
	writeFakeFile(t, filepath.Join(dir, "stream.jsonl"), raw, 0600)
	return dir, helpers
}

// fakeResources returns where the fake at path keeps its files, the directory
// its marker names else the bundle's Resources beside MacOS, and whether the
// fake is a marked plain file.
func fakeResources(t *testing.T, path string) (string, bool) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if resources, ok := fakeResourcesFromMarker(raw); ok {
		return resources, true
	}
	return filepath.Join(filepath.Dir(path), "..", "Resources"), false
}

func steeringObjectHelper(t *testing.T, installed string, edits []any) {
	t.Helper()
	if len(edits) == 0 {
		return
	}
	resolved, err := filepath.EvalSymlinks(installed)
	if err != nil {
		t.Fatal(err)
	}
	resources, marked := fakeResources(t, resolved)
	steeringWrite(t, filepath.Join(resources, "driver-edits.json"), edits)
	dir := t.TempDir()
	raw, err := os.ReadFile("testdata/fake-claude/main.go")
	if err != nil {
		t.Fatal(err)
	}
	const declaration = "func startHelper(path string) (*mcpHelper, error) {"
	if strings.Count(string(raw), declaration) != 1 {
		t.Fatal("fake helper declaration changed")
	}
	raw = []byte(strings.Replace(string(raw), declaration, "func baseStartHelper(path string) (*mcpHelper, error) {", 1))
	// A permanently pending session keeps answering status polls until the
	// engine's isolation bound; exhausting the capture would invent an agent exit.
	const nextReply = "reply := capture.controls[replyIndex]\n\t\treplyIndex++"
	if strings.Count(string(raw), nextReply) != 1 {
		t.Fatal("fake control loop changed")
	}
	raw = []byte(strings.Replace(string(raw), nextReply, `reply := capture.controls[replyIndex]
 if message.Request.Subtype == "mcp_status" && reply.Request != "mcp_status" && replyIndex > 0 && capture.controls[replyIndex-1].Request == "mcp_status" {
  reply = capture.controls[replyIndex-1]
 } else { replyIndex++ }`, 1))
	writeFakeFile(t, filepath.Join(dir, "main.go"), raw, 0600)
	for _, name := range []string{"edits.go", "process_start_darwin.go", "process_start_linux.go", "process_start_other.go"} {
		copyFakeFile(t, filepath.Join("testdata/fake-claude", name), filepath.Join(dir, name), 0600)
	}
	writeFakeFile(t, filepath.Join(dir, "helper.go"), []byte(steeringObjectHelperSource), 0600)
	writeFakeFile(t, filepath.Join(dir, "go.mod"), []byte("module synthetic/steeringdriver\n\ngo 1.27.4\n"), 0600)
	suitebuild.BuildAt(t, dir, ".", "", resolved, steeringBuildEnvironment())
	if marked {
		markFakeResources(t, resolved, resources)
	}
}

func steeringBuildEnvironment() []string {
	var entries []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key != "GOPROXY" && key != "GOSUMDB" && key != "GOTOOLCHAIN" {
			entries = append(entries, entry)
		}
	}
	return append(entries, "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
}

const steeringObjectHelperSource = `package main
import (
 "encoding/binary"
 "encoding/json"
 "errors"
 "net"
 "os"
 "os/exec"
 "path/filepath"
 "time"
)
func startHelper(path string) (*mcpHelper,error) {
 executable,err:=os.Executable();if err!=nil{return nil,err}
 var edits []struct { HelperEnv []string ` + "`json:\"helper_env\"`" + `; Hellos []struct {Token string ` + "`json:\"token\"`" + `;Build string ` + "`json:\"build_id\"`" + `} ` + "`json:\"hellos\"`" + ` }
 if err=readJSON(filepath.Join(resourcesDirectory(executable),"driver-edits.json"),&edits);err!=nil{return nil,err}
 var config struct { Servers map[string]struct {Command string;Args []string} ` + "`json:\"mcpServers\"`" + ` }
 if err=readJSON(path,&config);err!=nil{return nil,err}
 service:=config.Servers["service"]
 for _,edit:=range edits {
  if len(edit.HelperEnv)>0 {
   cmd:=exec.Command(service.Command,service.Args...)
   cmd.Env=[]string{}
   for _,name:=range edit.HelperEnv {cmd.Env=append(cmd.Env,name+"=synthetic-helper-value")}
   cmd.Stderr=os.Stderr
   if err=cmd.Run();err==nil {return nil,errors.New("helper unexpectedly accepted forbidden environment")}
   time.Sleep(time.Minute)
   return nil,errors.New("helper refused environment")
  }
  if edit.Hellos!=nil {
   args:=service.Args
   // The helper CLI uses paired flags following its hidden command.
   flags:=map[string]string{}
   for i:=1;i+1<len(args);i+=2 {flags[args[i]]=args[i+1]}
   accepted:=false
   for _,hello:=range edit.Hellos {
    if hello.Token=="trial"&&hello.Build=="ours" {accepted=true;break}
    token,build:=hello.Token,hello.Build
    if token=="trial" {token=flags["--token"]}
    if build=="ours" {build=flags["--build"]}
    connection,err:=net.DialTimeout("unix",flags["--socket"],time.Second);if err!=nil{return nil,err}
    if err=connection.SetDeadline(time.Now().Add(time.Second));err!=nil {connection.Close();return nil,err}
    body,marshalErr:=json.Marshal(map[string]any{"token":token,"build_id":build,"version":1})
    if marshalErr!=nil {connection.Close();return nil,marshalErr}
    frame:=make([]byte,4+len(body));binary.BigEndian.PutUint32(frame[:4],uint32(len(body)));copy(frame[4:],body)
    _,err=connection.Write(frame)
    if err!=nil {connection.Close();return nil,err}
    var reply [1]byte
    connection.Read(reply[:])
    if err=connection.Close();err!=nil{return nil,err}
   }
   if !accepted {time.Sleep(time.Minute);return nil,errors.New("no accepted helper hello")}
  }
 }
 return baseStartHelper(path)
}
`

func TestSteeringObjectCapture(t *testing.T) {
	root := t.TempDir()
	original := []byte("{\"type\":\"assistant\",\"message\":{\"model\":\"original\",\"content\":[]}}\n")
	writeFakeFile(t, filepath.Join(root, "stream.jsonl"), original, 0600)
	writeFakeFile(t, filepath.Join(root, "meta.json"), []byte(`{"stderr":"probe warning","claude_code":"version"}`), 0600)
	edits := []any{map[string]any{"stream_events": []any{map[string]any{"type": "system", "subtype": "api_retry"}}}, map[string]any{"served_model": "other"}, map[string]any{"helper_env": []any{"SYNTHETIC_SUBSCRIPTION"}}}
	capture, helpers := steeringObjectCapture(t, root, edits)
	raw, err := os.ReadFile(filepath.Join(capture, "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "{\"subtype\":\"api_retry\",\"type\":\"system\"}\n{\"message\":{\"content\":[],\"model\":\"other\"},\"type\":\"assistant\"}\n"
	if u19Read(t, filepath.Join(capture, "meta.json"))["stderr"] != "" {
		t.Fatal("replayed probe metadata as stream evidence")
	}
	if u19Read(t, filepath.Join(root, "meta.json"))["stderr"] != "probe warning" {
		t.Fatal("changed original metadata")
	}
	if string(raw) != want {
		t.Fatalf("derived stream %s", raw)
	}
	if len(helpers) != 1 || spelling(helpers[0]) != `{"helper_env":["SYNTHETIC_SUBSCRIPTION"]}` {
		t.Fatalf("helper edits %v", helpers)
	}
	raw, err = os.ReadFile(filepath.Join(root, "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, original) {
		t.Fatal("changed original capture")
	}
}
