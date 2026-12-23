// Package implements a code generator outputting
// Dart code for type definitions and JSON routines.
package dart

import (
	"fmt"
	"strings"

	an "github.com/benoitkugler/gomacro/analysis"
	gen "github.com/benoitkugler/gomacro/generator"
)

// lowerFirst converts field names to the Dart convention
func lowerFirst(s string) string {
	return strings.ToLower(s[0:1]) + s[1:]
}

// typeName returns the Dart string used to refer to this type
// (not to be confused with the type declaration)
func typeName(typ an.Type) string {
	switch typ := typ.(type) {
	case *an.Pointer:
		panic("pointers not handled by the Dart generator")
	case *an.Basic: // may be named or not
		switch typ.Kind() {
		case an.BKBool:
			return "bool"
		case an.BKInt:
			return "int"
		case an.BKFloat:
			return "double"
		case an.BKString:
			return "String"
		default:
			panic(an.ExhaustiveBasicKindSwitch)
		}
	case *an.Time:
		return "DateTime"
	case *an.Array:
		return fmt.Sprintf("List<%s>", typeName(typ.Elem))
	case *an.Map:
		return fmt.Sprintf("Map<%s,%s>", typeName(typ.Key), typeName(typ.Elem))
	case *an.Named, *an.Struct, *an.Enum, *an.Union: // these types are always named
		return strings.Title(an.LocalName(typ)) // Dart convention
	default:
		panic(an.ExhaustiveTypeSwitch + fmt.Sprintf(": %T", typ))
	}
}

// jsonHelpersFile returns the name of the output file defining
// the JSON conversion functions used for [typ], as returned
// by [jsonID]. It returns "" when those functions are emitted
// in the same file as the declarations using them.
// This is required to add the correct imports: for a named type
// with a basic underlying (e.g. `type RoomID string`), the JSON code
// calls the predefined `stringFromJson`/`stringToJson` helpers,
// living in the predefined file, while the typedef itself is
// generated in the type's own file.
func (buf buffer) jsonHelpersFile(typ an.Type) string {
	switch typ := typ.(type) {
	case *an.Named:
		switch typ.Underlying.(type) {
		case *an.Array, *an.Map:
			// the helpers are generated alongside the typedef
			return ""
		default:
			// basic or time underlying: the helpers are the predefined ones
			return buf.linker.GetOutput(typ.Underlying.Type())
		}
	case *an.Basic, *an.Time:
		return buf.linker.GetOutput(typ.Type())
	default:
		return ""
	}
}

func (buf buffer) codeForNamed(typ *an.Named) gen.Declaration {
	// type wrapper
	code := fmt.Sprintf(`
	// %s
	typedef %s = %s;
	
	%s
	`, gen.Origin(typ), typeName(typ), typeName(typ.Underlying),
		jsonForNamed(typ),
	)
	out := gen.Declaration{ID: typeName(typ), Content: code}

	// recurse for the underlying code; its helpers live in another file
	// (e.g. predefined.dart for basic types) but are not used here.
	buf.generate(typ.Underlying, buf.linker.GetOutput(typ.Type()))

	return out
}

func (buf buffer) codeForBasic(typ *an.Basic) (gen.Declaration, string) {
	importFile := buf.linker.GetOutput(typ.Type())
	// nothing to declare, since basic types are predeclared
	return gen.Declaration{ID: typeName(typ) + "_json", Content: jsonForBasic(typ)}, importFile
}

func codeForTime(_ *an.Time) gen.Declaration {
	return gen.Declaration{ID: "__DateTime_json", Content: jsonForTime()}
}

func (buf buffer) codeForArray(typ *an.Array, parentOutputFile string) (gen.Declaration, []string) {
	out := gen.Declaration{ID: jsonID(typ), Content: jsonForArray(typ)}

	// recurse for the element
	importS := buf.generate(typ.Elem, parentOutputFile)
	imports := []string{importS}
	if helpersFile := buf.jsonHelpersFile(typ.Elem); helpersFile != "" {
		imports = append(imports, helpersFile)
	}
	return out, imports
}

func (buf buffer) codeForMap(typ *an.Map, parentOutputFile string) (gen.Declaration, []string) {
	out := gen.Declaration{ID: jsonID(typ), Content: jsonForMap(typ)}

	// recurse for the key and element
	importKey := buf.generate(typ.Key, parentOutputFile)
	importElem := buf.generate(typ.Elem, parentOutputFile)

	imports := []string{importKey, importElem}
	if helpersFile := buf.jsonHelpersFile(typ.Key); helpersFile != "" {
		imports = append(imports, helpersFile)
	}
	if helpersFile := buf.jsonHelpersFile(typ.Elem); helpersFile != "" {
		imports = append(imports, helpersFile)
	}

	return out, imports
}

func codeForEnum(typ *an.Enum) gen.Declaration {
	name := typeName(typ)

	var names, values, comments, labels []string
	for _, v := range typ.Members {
		if !v.Const.Exported() {
			continue
		}
		// trim a xxx_ suffix
		vName := lowerFirst(v.Const.Name())
		_, after, found := strings.Cut(vName, "_")
		if found {
			vName = after
		}
		names = append(names, lowerFirst(vName))
		comments = append(comments, fmt.Sprintf("%q", v.Comment))
		values = append(values, v.Const.Val().String())
		labels = append(labels, fmt.Sprintf("case %s.%s: return %q;", name, lowerFirst(vName), v.Comment))
	}

	var fromValue string
	if typ.IsIota { // we can just use Dart builtin enums
		fromValue = fmt.Sprintf(`static %s fromValue(int i) {
			return %s.values[i];
		}
		
		int toValue() {
			return index;
		}
		`, name, name)
	} else { // add lookup array
		valueType := "String"
		if typ.IsInteger() {
			valueType = "int"
		}
		fromValue = fmt.Sprintf(`
		static const _values = [
			%s
		];
		static %s fromValue(%s s) {
			return %s.values[_values.indexOf(s)];
		}
	
		%s toValue() {
			return _values[index];
		}
		`, strings.Join(values, ", "), name, valueType, name, valueType)
	}

	enumDecl := fmt.Sprintf(`enum  %s {
		%s
	}
	
	extension _%sExt on %s {
		%s
	}

	String %sLabel(%s v) {
		switch (v) {
			%s
		}
	}
	`, name, strings.Join(names, ", "),
		name, name, fromValue,
		lowerFirst(name), name, strings.Join(labels, "\n"),
	)

	content := "// " + gen.Origin(typ) + "\n" + enumDecl
	content += "\n" + jsonForEnum(typ)

	return gen.Declaration{ID: name, Content: content}
}

func (buf buffer) codeForUnion(typ *an.Union) (gen.Declaration, []string) {
	var importMembers []string
	// recurse
	for _, member := range typ.Members {
		imp := buf.generate(member, buf.linker.GetOutput(typ.Type()))
		importMembers = append(importMembers, imp)

		// the JSON helpers may be defined in another file
		// (e.g. predefined.dart for named basic types)
		if helpersFile := buf.jsonHelpersFile(member); helpersFile != "" {
			importMembers = append(importMembers, helpersFile)
		}
	}

	name := typeName(typ)
	content := fmt.Sprintf(`
	/// %s
	abstract class %s {}
	`, gen.Origin(typ), name)

	content += jsonForUnion(typ)

	out := gen.Declaration{ID: name, Content: content}
	return out, importMembers
}

func (buf buffer) codeForStruct(typ *an.Struct) (gen.Declaration, []string) {
	var fields, initFields, interpolatedFields, importForFields []string
	for _, field := range typ.Fields {
		if !field.Exported() {
			continue
		}

		var tn string
		if field.IsOpaqueFor("dart") {
			// use dynamic
			tn = "dynamic"
		} else {
			// recurse
			importField := buf.generate(field.Type, buf.linker.GetOutput(typ.Name))
			importForFields = append(importForFields, importField)

			// the JSON helpers may be defined in another file
			// (e.g. predefined.dart for named basic types)
			if helpersFile := buf.jsonHelpersFile(field.Type); helpersFile != "" {
				importForFields = append(importForFields, helpersFile)
			}

			tn = typeName(field.Type)
		}

		dartFieldName := lowerFirst(field.JSONName()) // convert to dart convention

		fields = append(fields, fmt.Sprintf("final %s %s;", tn, dartFieldName))
		initFields = append(initFields, fmt.Sprintf("this.%s", dartFieldName))
		interpolatedFields = append(interpolatedFields, fmt.Sprintf("$%s", dartFieldName))
	}

	implements := make([]string, 0, len(typ.Implements))
	for _, imp := range typ.Implements {
		if !imp.IsExported() {
			continue
		}
		implements = append(implements, an.LocalName(imp))
	}
	var implementCode string
	if len(implements) != 0 {
		implementCode = "implements " + strings.Join(implements, ", ")
	}

	name := typeName(typ)

	out := gen.Declaration{
		ID: name, Content: fmt.Sprintf(`
		// %s
		class %s %s {
		%s

		const %s(%s);

		@override
		String toString() {
			return "%s(%s)";
		}
		}
		
		%s
	`, gen.Origin(typ), name, implementCode,
			strings.Join(fields, "\n"), name, strings.Join(initFields, ", "),
			name, strings.Join(interpolatedFields, ", "),
			jsonForStruct(typ),
		),
	}

	return out, importForFields
}
