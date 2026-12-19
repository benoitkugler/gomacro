package dart

import (
	"fmt"
	"path/filepath"
	"sort"

	an "github.com/benoitkugler/gomacro/analysis"
	"github.com/benoitkugler/gomacro/analysis/httpapi"
)

// HttpApiImports returns the Dart files whose declarations are referenced by
// the generated HTTP API code: the files defining the types used by the
// endpoints and the files defining their JSON helpers.
// [rootDir] is the common source root used by [an.NewLinker], and [outputFile]
// is the file the API is written to (it is never imported by itself).
func HttpApiImports(endpoints []httpapi.Endpoint, apiAnalysis *an.Analysis, rootDir, outputFile string) []string {
	lk := an.NewLinker(rootDir, []*an.Analysis{apiAnalysis})
	lk.Extension = ".dart"

	files := make(map[string]bool)
	self := filepath.Base(outputFile)
	visited := make(map[an.Type]bool)

	add := func(file string) {
		if file == "" || file == self {
			return
		}
		files[file] = true
	}

	var collect func(an.Type)
	collect = func(ty an.Type) {
		if ty == nil || visited[ty] {
			return
		}
		visited[ty] = true

		// file holding the type declaration
		add(lk.GetOutput(ty.Type()))

		// file holding its JSON helpers
		switch ty := ty.(type) {
		case *an.Named:
			if _, isContainer := ty.Underlying.(*an.Array); !isContainer {
				if _, isContainer = ty.Underlying.(*an.Map); !isContainer {
					add(lk.GetOutput(ty.Underlying.Type()))
				}
			}
			collect(ty.Underlying)
		case *an.Basic, *an.Time:
			add(lk.GetOutput(ty.Type()))
		case *an.Array:
			// anonymous arrays put their helpers in the parent file, i.e.
			// predefined.dart when they are used directly by an endpoint
			add(lk.GetOutput(ty.Type()))
			collect(ty.Elem)
		case *an.Map:
			add(lk.GetOutput(ty.Type()))
			collect(ty.Key)
			collect(ty.Elem)
		case *an.Pointer:
			collect(ty.Elem)
		}
	}

	for _, ep := range endpoints {
		ct := ep.Contract
		collect(ct.InputBody)
		collect(ct.Return)
		for _, p := range ct.InputQueryParams {
			collect(p.Type)
		}
		for _, p := range ct.InputPathParams {
			collect(p.Type)
		}
		for _, p := range ct.InputForm.ValueNames {
			collect(p.Type)
		}
		collect(ct.InputForm.JSON.Type)
	}

	out := make([]string, 0, len(files))
	for file := range files {
		out = append(out, fmt.Sprintf("'%s'", file))
	}
	sort.Strings(out)
	return out
}
