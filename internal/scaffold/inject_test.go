package scaffold

import (
	"bytes"
	"strings"
	"testing"
)

func TestInjectCodeToPos(t *testing.T) {
	source := []byte(`package example
import (
 // #inject:moduleImport (keep this marker)
)
func values() []string { return []string{
 // #inject:module
} }
`)
	positions := map[string]string{
		"// #inject:moduleImport": `"fmt"`,
		"// #inject:module":       `fmt.Sprint("billing"),`,
	}
	result, err := InjectCodeToPos(source, positions)
	if err != nil {
		t.Fatal(err)
	}
	again, err := InjectCodeToPos(result, positions)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(result, again) {
		t.Fatal("injection is not idempotent")
	}
	if !strings.Contains(string(result), "// #inject:moduleImport (keep this marker)") {
		t.Fatal("marker removed")
	}
	if strings.Count(string(result), `fmt.Sprint("billing")`) != 1 {
		t.Fatal("incorrect snippet count")
	}
}

func TestInjectionRejectsInvalidMarkers(t *testing.T) {
	for _, source := range []string{
		"package example\n",
		"package example\n// #inject:module\n// #inject:module\n",
		"package example // #inject:module\n",
		"package example\nvar text = `// #inject:module`\n",
		"package example\n// #inject:moduleImport\n",
	} {
		if _, err := InjectCodeToPos([]byte(source), map[string]string{"// #inject:module": "var name string"}); err == nil {
			t.Fatalf("accepted invalid marker in %q", source)
		}
	}
}

func TestMissingMarkerDoesNotCreateScaffold(t *testing.T) {
	root := fixture(t)
	original := read(t, root, "api/v1/module.go")
	write(t, root, "api/v1/module.go", strings.ReplaceAll(original, "// #inject:module\n", ""))
	err := Run([]string{"add", "api", "invoices", "--transport", "http", "--dir", root}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "missing injection marker") {
		t.Fatal("expected missing marker error, got", err)
	}
	p, _, err := generate(root, "add api", "invoices", "http", "v1")
	if err == nil || p != nil {
		t.Fatal("partial plan returned")
	}
	// A second attempt must still reach marker validation, rather than a file collision.
	err = Run([]string{"add", "api", "invoices", "--transport", "http", "--dir", root}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "missing injection marker") {
		t.Fatal("partial scaffold was written", err)
	}
}

func TestCodeGenParams(t *testing.T) {
	p := NewCodeGenParams("admin", "UserProfile")
	if p.EntityPascal != "UserProfile" || p.EntityCamel != "userProfile" || p.EntitySnake != "user_profile" || p.EntityKebab != "user-profile" || p.EntityAllLower != "userprofile" || p.EntityUpperSnake != "USER_PROFILE" || p.Table != "user_profiles" || p.APIPascal != "Admin" {
		t.Fatalf("unexpected names: %+v", p)
	}
}
