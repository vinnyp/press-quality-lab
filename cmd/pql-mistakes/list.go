package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type listed struct {
	Dir, ImportPath                                                                                                                                string
	GoFiles, CgoFiles, CFiles, CXXFiles, MFiles, HFiles, FFiles, SFiles, SwigFiles, SwigCXXFiles, SysoFiles, EmbedFiles, TestGoFiles, XTestGoFiles []string
}

func (x executor) listing(root string, args ...string) ([]listed, error) {
	out, err := x.goCommand(root, job{}, append([]string{"list", "-json"}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("go list: %s: %w", out, err)
	}
	d := json.NewDecoder(bytes.NewReader(out))
	var result []listed
	for {
		var p listed
		if err := d.Decode(&p); err != nil {
			if err == io.EOF {
				break
			}
			return nil, err
		}
		result = append(result, p)
	}
	return result, nil
}
func (x executor) allowed(root, tag string, commands []string) (map[string]bool, error) {
	var err error
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	sets := []map[string]bool{}
	for _, tags := range []string{"", tag} {
		args := []string{"-deps"}
		if tags != "" {
			args = append(args, "-tags", tags)
		}
		args = append(args, commands...)
		packages, err := x.listing(root, args...)
		if err != nil {
			return nil, err
		}
		files := map[string]bool{}
		for _, p := range packages {
			for _, group := range [][]string{p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles, p.FFiles, p.SFiles, p.SwigFiles, p.SwigCXXFiles, p.SysoFiles, p.EmbedFiles} {
				for _, file := range group {
					absolute := filepath.Join(p.Dir, file)
					relative, err := filepath.Rel(root, absolute)
					if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
						continue
					}
					info, err := os.Lstat(absolute)
					if err != nil {
						return nil, err
					}
					if !info.Mode().IsRegular() {
						continue
					}
					files[filepath.ToSlash(relative)] = true
				}
			}
		}
		sets = append(sets, files)
	}
	for name := range sets[0] {
		if !sets[1][name] {
			delete(sets[0], name)
		}
	}
	return sets[0], nil
}
func chooseJob(table []job, ref testRef) (job, error) {
	for _, j := range table {
		if j.ID == ref.Job {
			if !strings.HasPrefix(ref.Package, "./") || strings.Contains(ref.Package, "..") || strings.ContainsAny(ref.Package, "\\\n\r\t ") {
				return j, fmt.Errorf("package must be one relative package")
			}
			if !slices.Contains(j.Packages, "./...") && !slices.Contains(j.Packages, ref.Package) {
				return j, fmt.Errorf("test package is outside job %s", j.ID)
			}
			top := strings.Split(ref.Name, "/")[0]
			if !goTestName(top) || strings.Contains(ref.Name, "//") || strings.HasSuffix(ref.Name, "/") {
				return j, fmt.Errorf("invalid test name")
			}
			if j.Pattern != "" {
				re, err := regexp.Compile(strings.Split(j.Pattern, "/")[0])
				if err != nil {
					return j, err
				}
				if !re.MatchString(top) {
					return j, fmt.Errorf("test is outside job pattern")
				}
			}
			return j, nil
		}
	}
	return job{}, fmt.Errorf("test is outside the job table: %s", ref.Job)
}
func (x executor) topTest(root string, j job, ref testRef) (string, error) {
	args := []string{}
	if j.Tags != "" {
		args = append(args, "-tags", j.Tags)
	}
	args = append(args, ref.Package)
	ps, err := x.listing(root, args...)
	if err != nil {
		return "", err
	}
	if len(ps) != 1 {
		return "", fmt.Errorf("test must name one package")
	}
	p := ps[0]
	top := strings.Split(ref.Name, "/")[0]
	for _, file := range append(p.TestGoFiles, p.XTestGoFiles...) {
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.Dir, file), nil, 0)
		if err != nil {
			return "", err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && fn.Name.Name == top {
				return p.ImportPath, nil
			}
		}
	}
	return "", fmt.Errorf("top-level test %s does not exist", top)
}

func goTestName(name string) bool {
	if !strings.HasPrefix(name, "Test") {
		return false
	}
	if len(name) == len("Test") {
		return true
	}
	first, _ := utf8.DecodeRuneInString(name[len("Test"):])
	return !unicode.IsLower(first)
}
