package importguard

import (
	"reflect"
	"testing"
)

func TestPR16BareBuilderControls(t *testing.T) {
	// KTD19: package-local and dot-imported references cannot arm untagged tests.
	for _, row := range []struct {
		name, source string
		want         []string
	}{
		{"Local", "package confine\nvar b=ProductionBuilder", []string{"untagged production selector"}},
		{"LocalDarwin", "package confine\nvar b=BuildDarwinSource", []string{"untagged production selector"}},
		{"Dot", `package p; import . "github.com/vinnyp/press-quality-lab/internal/confine"; var b=ProductionBuilder`, []string{"untagged production selector"}},
		{"DotDarwin", `package p; import . "github.com/vinnyp/press-quality-lab/internal/confine"; var b=BuildDarwinSource`, []string{"untagged production selector"}},
		{"OtherPackage", "package p\nvar b=ProductionBuilder", nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := testBuilderProblems("other_test.go", []byte(row.source))
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v %v want %v", got, err, row.want)
			}
		})
	}
}

func TestPR16CompositeBuilderControls(t *testing.T) {
	// KTD19: positional dependencies and aliased builder fields require refusal.
	for _, row := range []struct {
		name, source string
		want         []string
	}{
		{"ArmDot", `package p; import . "github.com/vinnyp/press-quality-lab/internal/confine"; var b=ProductionBuilder`, []string{"production selector outside arming function"}},
		{"ArmDotDarwin", `package p; import . "github.com/vinnyp/press-quality-lab/internal/confine"; var b=BuildDarwinSource`, []string{"production selector outside arming function"}},
		{"Elided", "package p; var d=[]grade.Dependencies{{builder}}", []string{"positional Dependencies literal"}},
		{"PointerElided", "package p; var d=[]*grade.Dependencies{{builder}}", []string{"positional Dependencies literal"}},
		{"MapElided", "package p; var d=map[string]grade.Dependencies{key: {builder}}", []string{"positional Dependencies literal"}},
		{"PointerElidedSafe", "package p; var d=[]*grade.Dependencies{{Builder: productionBuilder}}", nil},
		{"MapElidedSafe", "package p; var d=map[string]grade.Dependencies{key: {Builder: productionBuilder}}", nil},
		{"ElidedSafe", "package p; var d=[]grade.Dependencies{{Builder: productionBuilder}}", nil},
		{"Positional", "package p; var d=Dependencies{builder}", []string{"positional Dependencies literal"}},
		{"Qualified", "package p; var d=grade.Dependencies{builder}", []string{"positional Dependencies literal"}},
		{"Alias", "package p; var d=Alias{Builder: builder}", []string{"Builder field value"}},
		{"SafeAlias", "package p; var d=Alias{Builder: productionBuilder}", nil},
		{"SafeEmpty", "package p; var d=Dependencies{}", nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := armingProblems("other.go", []byte(row.source))
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v %v want %v", got, err, row.want)
			}
		})
	}
}
