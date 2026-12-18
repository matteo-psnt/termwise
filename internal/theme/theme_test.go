package theme

import (
	"reflect"
	"regexp"
	"testing"
)

var colourValue = regexp.MustCompile(`^(#[0-9a-f]{6}|[0-9]{1,2})$`)

// Every role of every theme is set to a hex or ANSI colour on both sides;
// only the terminal theme leaves code text to the terminal.
func TestEveryRoleIsAColour(t *testing.T) {
	for _, p := range All() {
		var walk func(path string, v reflect.Value)
		walk = func(path string, v reflect.Value) {
			if c, ok := v.Interface().(Color); ok {
				for side, val := range map[string]string{"light": c.Light, "dark": c.Dark} {
					if val == "" && p.Name == DefaultName && path == "Syntax.Text" {
						continue
					}
					if !colourValue.MatchString(val) {
						t.Errorf("%s %s %s = %q", p.Name, path, side, val)
					}
				}
				return
			}
			if v.Kind() == reflect.Struct {
				for i := range v.NumField() {
					f := v.Type().Field(i)
					if f.IsExported() && f.Type.Kind() == reflect.Struct {
						walk(joinPath(path, f.Name), v.Field(i))
					}
				}
			}
		}
		walk("", reflect.ValueOf(p))
	}
}

func joinPath(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}

func TestUnknownNameFallsBackToTerminal(t *testing.T) {
	if got := Get("forest").Name; got != DefaultName {
		t.Errorf("Get(forest) = %q, want %q", got, DefaultName)
	}
	if IsValid("forest") {
		t.Error("forest is no longer a theme")
	}
}

func TestNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, n := range Names() {
		if seen[n] {
			t.Errorf("duplicate theme %q", n)
		}
		seen[n] = true
	}
}
