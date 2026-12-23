package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestHasDart(t *testing.T) {
	tests := []struct {
		name    string
		actions Actions
		want    bool
	}{
		{
			name:    "empty",
			actions: nil,
			want:    false,
		},
		{
			name: "only go action",
			actions: Actions{
				{Mode: goUnionsGen, Output: "out.go"},
			},
			want: false,
		},
		{
			name: "dart action",
			actions: Actions{
				{Mode: dartGen, Output: "out.dart"},
			},
			want: true,
		},
		{
			name: "dart api action only",
			actions: Actions{
				{Mode: dartApiGen, Output: "api.dart"},
			},
			want: true,
		},
		{
			name: "dart api alongside go action",
			actions: Actions{
				{Mode: goUnionsGen, Output: "out.go"},
				{Mode: dartApiGen, Output: "api.dart"},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.actions.hasDart(); got != tt.want {
				t.Fatalf("hasDart() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDartApiGeneratesRouteTypes checks that a dart/api action alone generates
// both the HTTP client and the Dart types (plus their JSON helpers) used by the
// routes, without requiring a separate dart action.
func TestDartApiGeneratesRouteTypes(t *testing.T) {
	dir := t.TempDir()
	apiFile := filepath.Join(dir, "api.dart")

	conf := Config{
		"_dart": {{Mode: dartGen, Output: dir}},
		"test/dartapi/routes.go": {{
			Mode:   dartApiGen,
			Output: apiFile,
		}},
	}
	if err := conf.run(true, false); err != nil {
		t.Fatal(err)
	}

	api, err := os.ReadFile(apiFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(api), "class UsersApi") {
		t.Fatalf("missing UsersApi in generated API:\n%s", api)
	}
	for _, imp := range []string{"dartapi.dart", "predefined.dart"} {
		if !strings.Contains(string(api), "import '"+imp+"';") {
			t.Fatalf("generated API missing import %q:\n%s", imp, api)
		}
	}

	// Every local import in the API file must have a matching generated file.
	re := regexp.MustCompile(`import '([^']+)';`)
	for _, match := range re.FindAllStringSubmatch(string(api), -1) {
		imp := match[1]
		if strings.HasPrefix(imp, "package:") || strings.HasPrefix(imp, "dart:") {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, imp)); err != nil {
			t.Fatalf("API imports %q but the file was not generated: %v", imp, err)
		}
	}

	types, err := os.ReadFile(filepath.Join(dir, "dartapi.dart"))
	if err != nil {
		t.Fatalf("missing generated types file: %v", err)
	}
	for _, want := range []string{
		"typedef UserID = int;",
		"class User",
		"class CreateUserRequest",
		"User userFromJson(",
		"CreateUserRequest createUserRequestFromJson(",
	} {
		if !strings.Contains(string(types), want) {
			t.Errorf("generated types missing %q:\n%s", want, types)
		}
	}

	predefined, err := os.ReadFile(filepath.Join(dir, "predefined.dart"))
	if err != nil {
		t.Fatalf("missing predefined.dart: %v", err)
	}
	for _, want := range []string{
		"intFromJson",
		"stringFromJson",
		"boolFromJson",
	} {
		if !strings.Contains(string(predefined), want) {
			t.Errorf("predefined.dart missing %q:\n%s", want, predefined)
		}
	}
}
