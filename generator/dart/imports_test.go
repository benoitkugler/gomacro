package dart

import (
	"strings"
	"testing"

	"github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/generator"
)

// TestCrossPackageNamedBasic checks that files using a named type with a
// basic underlying type (e.g. `type RoomID string`) defined in another
// package correctly import `predefined.dart`, where the
// stringFromJson/stringToJson helpers are emitted.
func TestCrossPackageNamedBasic(t *testing.T) {
	source := "test/gosource/defs.go"
	pkg, err := analysis.LoadSource(source)
	if err != nil {
		t.Fatal(err)
	}
	an := analysis.NewAnalysisFromFile(pkg, source)

	decls := Generate("go/src/github.com/benoitkugler/gomacro/generator/dart/test/gosource", []*analysis.Analysis{an})

	var houseOut string
	for _, file := range decls {
		if file.Filename == "gosource.dart" {
			houseOut = generator.WriteDeclarations(file.Content)
		}
	}
	if houseOut == "" {
		t.Fatal("no output for gosource.dart")
	}
	if !strings.Contains(houseOut, "import 'predefined.dart';") {
		t.Errorf("gosource.dart does not import predefined.dart while calling the predefined JSON helpers:\n%s", houseOut)
	}
	if !strings.Contains(houseOut, "import 'gosource_other.dart';") {
		t.Errorf("gosource.dart does not import the file defining RoomID:\n%s", houseOut)
	}
}
