// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Arthur Rodrigues Xavier da Silva

// Package contractdump parses Go source files by path (without go/types) to
// produce a canonical dump of modapi's exported API: names, struct fields,
// field types, struct tags, interface methods, function signatures, and
// resolved constant values.
package contractdump

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type constVal struct {
	kind       string // "int", "uint", "string", "bool", "expr"
	i          int64
	u          uint64
	s          string
	b          bool
	isCmdKind  bool
}

func (v constVal) String() string {
	switch v.kind {
	case "int":
		return strconv.FormatInt(v.i, 10)
	case "uint":
		return strconv.FormatUint(v.u, 10)
	case "string":
		return strconv.Quote(v.s)
	case "bool":
		return strconv.FormatBool(v.b)
	default:
		return v.s
	}
}

func (v constVal) intValue() (int64, bool) {
	switch v.kind {
	case "int":
		return v.i, true
	case "uint":
		return int64(v.u), true
	default:
		return 0, false
	}
}

type constDecl struct {
	file    *parsedFile
	typ     ast.Expr
	expr    ast.Expr
	iotaVal int
}

type typeDecl struct {
	file  *parsedFile
	alias bool
	expr  ast.Expr
}

type parsedFile struct {
	name    string
	imports map[string]string // alias -> import path
	astFile *ast.File
}

type parsedPkg struct {
	importPath string
	files      []*parsedFile
	consts     map[string]*constDecl
	types      map[string]*typeDecl
	funcs      map[string]*ast.FuncDecl
	funcFiles  map[string]*parsedFile
	vars       map[string]struct {
		file *parsedFile
		spec *ast.ValueSpec
		idx  int
	}
}

type loader struct {
	roots       []string
	fset        *token.FileSet
	pkgs        map[string]*parsedPkg
	constMemo   map[string]constVal
	constActive map[string]bool
	modapiAlias map[string]string // "pkgPath.TypeName" -> "modapiName"
}

func newLoader(roots []string) *loader {
	return &loader{
		roots:       roots,
		fset:        token.NewFileSet(),
		pkgs:        map[string]*parsedPkg{},
		constMemo:   map[string]constVal{},
		constActive: map[string]bool{},
		modapiAlias: map[string]string{},
	}
}

func (l *loader) resolveDir(importPath string) (string, bool) {
	candidates := []string{}
	if after, ok := strings.CutPrefix(importPath, "rimworld-go/pkg/"); ok {
		for _, r := range l.roots {
			candidates = append(candidates, filepath.Join(r, after))
			candidates = append(candidates, filepath.Join(r, "pkg", after))
		}
	} else if after, ok := strings.CutPrefix(importPath, "rimworld-go/"); ok {
		for _, r := range l.roots {
			candidates = append(candidates, filepath.Join(r, after))
		}
	}
	for _, dir := range candidates {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, true
		}
	}
	return "", false
}

func (l *loader) load(importPath string) (*parsedPkg, error) {
	if p, ok := l.pkgs[importPath]; ok {
		return p, nil
	}
	dir, ok := l.resolveDir(importPath)
	if !ok {
		return nil, fmt.Errorf("cannot resolve package %q in roots %v", importPath, l.roots)
	}
	return l.loadDir(importPath, dir)
}

func (l *loader) loadDir(importPath, dir string) (*parsedPkg, error) {
	if p, ok := l.pkgs[importPath]; ok {
		return p, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	pkg := &parsedPkg{
		importPath: importPath,
		consts:     map[string]*constDecl{},
		types:      map[string]*typeDecl{},
		funcs:      map[string]*ast.FuncDecl{},
		funcFiles:  map[string]*parsedFile{},
		vars: map[string]struct {
			file *parsedFile
			spec *ast.ValueSpec
			idx  int
		}{},
	}
	l.pkgs[importPath] = pkg

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		f, err := parser.ParseFile(l.fset, path, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		pf := &parsedFile{
			name:    e.Name(),
			imports: map[string]string{},
			astFile: f,
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			alias := ""
			if imp.Name != nil {
				alias = imp.Name.Name
			} else {
				parts := strings.Split(p, "/")
				alias = parts[len(parts)-1]
			}
			pf.imports[alias] = p
		}
		pkg.files = append(pkg.files, pf)

		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				switch d.Tok {
				case token.CONST:
					var prevType ast.Expr
					var prevVals []ast.Expr
					for iotaIdx, spec := range d.Specs {
						vs := spec.(*ast.ValueSpec)
						if len(vs.Values) > 0 {
							prevType = vs.Type
							prevVals = vs.Values
						}
						for i, ident := range vs.Names {
							if ident.Name == "_" {
								continue
							}
							var expr ast.Expr
							if i < len(prevVals) {
								expr = prevVals[i]
							}
							pkg.consts[ident.Name] = &constDecl{
								file:    pf,
								typ:     prevType,
								expr:    expr,
								iotaVal: iotaIdx,
							}
						}
					}
				case token.TYPE:
					for _, spec := range d.Specs {
						ts := spec.(*ast.TypeSpec)
						pkg.types[ts.Name.Name] = &typeDecl{
							file:  pf,
							alias: ts.Assign.IsValid(),
							expr:  ts.Type,
						}
					}
				case token.VAR:
					for _, spec := range d.Specs {
						vs := spec.(*ast.ValueSpec)
						for i, ident := range vs.Names {
							if ident.Name == "_" {
								continue
							}
							pkg.vars[ident.Name] = struct {
								file *parsedFile
								spec *ast.ValueSpec
								idx  int
							}{file: pf, spec: vs, idx: i}
						}
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil {
					pkg.funcs[d.Name.Name] = d
					pkg.funcFiles[d.Name.Name] = pf
				}
			}
		}
	}
	return pkg, nil
}

func (l *loader) isCommandKindType(pkg *parsedPkg, pf *parsedFile, typ ast.Expr) bool {
	if typ == nil {
		return false
	}
	switch t := typ.(type) {
	case *ast.Ident:
		return pkg.importPath == "rimworld-go/internal/domain/sim/command" && t.Name == "Kind"
	case *ast.SelectorExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			if target, ok := pf.imports[id.Name]; ok {
				return target == "rimworld-go/internal/domain/sim/command" && t.Sel.Name == "Kind"
			}
		}
	}
	return false
}

func (l *loader) evalConst(pkg *parsedPkg, name string) (constVal, error) {
	key := pkg.importPath + "." + name
	if v, ok := l.constMemo[key]; ok {
		return v, nil
	}
	if l.constActive[key] {
		return constVal{}, fmt.Errorf("const cycle on %s", key)
	}
	cd, ok := pkg.consts[name]
	if !ok {
		return constVal{}, fmt.Errorf("const %s not found in %s", name, pkg.importPath)
	}
	l.constActive[key] = true
	defer delete(l.constActive, key)

	v, err := l.evalExpr(pkg, cd.file, cd.expr, cd.iotaVal)
	if err != nil {
		return constVal{}, fmt.Errorf("eval %s: %w", key, err)
	}
	if l.isCommandKindType(pkg, cd.file, cd.typ) {
		v.isCmdKind = true
	}
	l.constMemo[key] = v
	return v, nil
}

func (l *loader) evalExpr(pkg *parsedPkg, pf *parsedFile, expr ast.Expr, iotaVal int) (constVal, error) {
	if expr == nil {
		return constVal{kind: "int", i: int64(iotaVal)}, nil
	}
	switch e := expr.(type) {
	case *ast.BasicLit:
		switch e.Kind {
		case token.INT:
			if i, err := strconv.ParseInt(e.Value, 0, 64); err == nil {
				return constVal{kind: "int", i: i}, nil
			}
			u, err := strconv.ParseUint(e.Value, 0, 64)
			if err != nil {
				return constVal{}, err
			}
			return constVal{kind: "uint", u: u}, nil
		case token.STRING:
			s, err := strconv.Unquote(e.Value)
			if err != nil {
				return constVal{}, err
			}
			return constVal{kind: "string", s: s}, nil
		default:
			return constVal{kind: "expr", s: e.Value}, nil
		}
	case *ast.Ident:
		switch e.Name {
		case "iota":
			return constVal{kind: "int", i: int64(iotaVal)}, nil
		case "true":
			return constVal{kind: "bool", b: true}, nil
		case "false":
			return constVal{kind: "bool", b: false}, nil
		default:
			return l.evalConst(pkg, e.Name)
		}
	case *ast.SelectorExpr:
		id, ok := e.X.(*ast.Ident)
		if !ok {
			return constVal{}, fmt.Errorf("unsupported selector in const")
		}
		targetPath, ok := pf.imports[id.Name]
		if !ok {
			return constVal{}, fmt.Errorf("unknown import alias %q in %s", id.Name, pkg.importPath)
		}
		targetPkg, err := l.load(targetPath)
		if err != nil {
			return constVal{}, err
		}
		return l.evalConst(targetPkg, e.Sel.Name)
	case *ast.ParenExpr:
		return l.evalExpr(pkg, pf, e.X, iotaVal)
	case *ast.UnaryExpr:
		v, err := l.evalExpr(pkg, pf, e.X, iotaVal)
		if err != nil {
			return constVal{}, err
		}
		iv, ok := v.intValue()
		if !ok {
			return constVal{}, fmt.Errorf("unary op on non-int")
		}
		switch e.Op {
		case token.SUB:
			return constVal{kind: "int", i: -iv}, nil
		case token.ADD:
			return v, nil
		case token.XOR:
			if v.kind == "uint" {
				return constVal{kind: "uint", u: ^v.u}, nil
			}
			return constVal{kind: "uint", u: ^uint64(iv)}, nil
		}
	case *ast.BinaryExpr:
		lv, err := l.evalExpr(pkg, pf, e.X, iotaVal)
		if err != nil {
			return constVal{}, err
		}
		rv, err := l.evalExpr(pkg, pf, e.Y, iotaVal)
		if err != nil {
			return constVal{}, err
		}
		if lv.kind == "string" && rv.kind == "string" && e.Op == token.ADD {
			return constVal{kind: "string", s: lv.s + rv.s}, nil
		}
		li, lok := lv.intValue()
		ri, rok := rv.intValue()
		if !lok || !rok {
			return constVal{}, fmt.Errorf("binary op on non-int")
		}
		isUint := lv.kind == "uint" || rv.kind == "uint"
		var out int64
		var uout uint64
		switch e.Op {
		case token.ADD:
			out, uout = li+ri, uint64(li)+uint64(ri)
		case token.SUB:
			out, uout = li-ri, uint64(li)-uint64(ri)
		case token.MUL:
			out, uout = li*ri, uint64(li)*uint64(ri)
		case token.QUO:
			out, uout = li/ri, uint64(li)/uint64(ri)
		case token.SHL:
			out, uout = li<<uint(ri), uint64(li)<<uint(ri)
		case token.SHR:
			out, uout = li>>uint(ri), uint64(li)>>uint(ri)
		case token.OR:
			out, uout = li|ri, uint64(li)|uint64(ri)
		case token.AND:
			out, uout = li&ri, uint64(li)&uint64(ri)
		case token.XOR:
			out, uout = li^ri, uint64(li)^uint64(ri)
		case token.AND_NOT:
			out, uout = li&^ri, uint64(li)&^uint64(ri)
		default:
			return constVal{}, fmt.Errorf("unsupported binary op %s", e.Op)
		}
		if isUint {
			return constVal{kind: "uint", u: uout, isCmdKind: lv.isCmdKind || rv.isCmdKind}, nil
		}
		return constVal{kind: "int", i: out, isCmdKind: lv.isCmdKind || rv.isCmdKind}, nil
	case *ast.CallExpr:
		if len(e.Args) == 1 {
			v, err := l.evalExpr(pkg, pf, e.Args[0], iotaVal)
			if err != nil {
				return constVal{}, err
			}
			if id, ok := e.Fun.(*ast.Ident); ok && (id.Name == "uint64" || id.Name == "uint32" || id.Name == "uint16" || id.Name == "uint8") {
				if iv, ok := v.intValue(); ok {
					v.kind = "uint"
					v.u = uint64(iv)
				}
			}
			if l.isCommandKindType(pkg, pf, e.Fun) {
				v.isCmdKind = true
			}
			return v, nil
		}
	}
	return constVal{}, fmt.Errorf("unsupported const expr %T", expr)
}

func isContractPackage(importPath string) bool {
	switch importPath {
	case "rimworld-go/pkg/modapi",
		"rimworld-go/pkg/behavior",
		"rimworld-go/pkg/event",
		"rimworld-go/internal/application/game/behavior",
		"rimworld-go/internal/application/game/configview",
		"rimworld-go/internal/application/game/savefmt",
		"rimworld-go/internal/application/game/tradeview",
		"rimworld-go/internal/application/game/visit",
		"rimworld-go/internal/domain/sim/event":
		return true
	}
	return false
}

func shouldExpandType(importPath, name string) bool {
	if isContractPackage(importPath) {
		return true
	}
	if importPath == "rimworld-go/internal/domain/economy/recipe" && (name == "Bill" || name == "IngredientGuard" || name == "GuardedBillRemoval") {
		return true
	}
	if importPath == "rimworld-go/internal/domain/sim/command" && name == "Command" {
		return true
	}
	return false
}

func (l *loader) resolveNamedType(pkg *parsedPkg, pf *parsedFile, name string) (*parsedPkg, *typeDecl, error) {
	seen := map[string]bool{}
	curPkg := pkg
	curName := name
	for {
		key := curPkg.importPath + "." + curName
		if seen[key] {
			return curPkg, nil, fmt.Errorf("type alias cycle on %s", key)
		}
		seen[key] = true
		td, ok := curPkg.types[curName]
		if !ok {
			return nil, nil, fmt.Errorf("type %s not found in %s", curName, curPkg.importPath)
		}
		if !td.alias {
			return curPkg, td, nil
		}
		switch rhs := td.expr.(type) {
		case *ast.Ident:
			if _, ok := curPkg.types[rhs.Name]; ok {
				curName = rhs.Name
				continue
			}
			return curPkg, td, nil
		case *ast.SelectorExpr:
			id, ok := rhs.X.(*ast.Ident)
			if !ok {
				return curPkg, td, nil
			}
			targetPath, ok := td.file.imports[id.Name]
			if !ok {
				return curPkg, td, nil
			}
			if !strings.HasPrefix(targetPath, "rimworld-go/") {
				return curPkg, td, nil
			}
			nextPkg, err := l.load(targetPath)
			if err != nil {
				return nil, nil, err
			}
			curPkg = nextPkg
			curName = rhs.Sel.Name
		default:
			return curPkg, td, nil
		}
	}
}

func (l *loader) buildModapiAliasMap(modapiPkg *parsedPkg) error {
	names := make([]string, 0, len(modapiPkg.types))
	for n := range modapiPkg.types {
		if ast.IsExported(n) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		td := modapiPkg.types[n]
		// Always register modapi's own name.
		selfKey := modapiPkg.importPath + "." + n
		if _, exists := l.modapiAlias[selfKey]; !exists {
			l.modapiAlias[selfKey] = n
		}
		if !td.alias {
			continue
		}
		defPkg, defTD, err := l.resolveNamedType(modapiPkg, td.file, n)
		if err != nil || defTD == nil {
			continue
		}
		// Find the defining type's name in defPkg.
		for dn, dtd := range defPkg.types {
			if dtd == defTD {
				k := defPkg.importPath + "." + dn
				if _, exists := l.modapiAlias[k]; !exists {
					l.modapiAlias[k] = n
				}
				break
			}
		}
	}
	return nil
}

func (l *loader) formatTypeRef(pkg *parsedPkg, pf *parsedFile, expr ast.Expr, active map[string]bool) (string, error) {
	switch t := expr.(type) {
	case *ast.Ident:
		if _, ok := pkg.types[t.Name]; ok {
			return l.formatNamedRef(pkg, t.Name, active)
		}
		return t.Name, nil
	case *ast.SelectorExpr:
		id, ok := t.X.(*ast.Ident)
		if !ok {
			return "", fmt.Errorf("unexpected selector X %T", t.X)
		}
		targetPath, ok := pf.imports[id.Name]
		if !ok {
			return id.Name + "." + t.Sel.Name, nil
		}
		if !strings.HasPrefix(targetPath, "rimworld-go/") {
			return targetPath + "." + t.Sel.Name, nil
		}
		targetPkg, err := l.load(targetPath)
		if err != nil {
			return "", err
		}
		return l.formatNamedRef(targetPkg, t.Sel.Name, active)
	case *ast.StarExpr:
		inner, err := l.formatTypeRef(pkg, pf, t.X, active)
		return "*" + inner, err
	case *ast.ArrayType:
		elem, err := l.formatTypeRef(pkg, pf, t.Elt, active)
		if err != nil {
			return "", err
		}
		if t.Len == nil {
			return "[]" + elem, nil
		}
		lv, err := l.evalExpr(pkg, pf, t.Len, 0)
		if err != nil {
			return "", err
		}
		return "[" + lv.String() + "]" + elem, nil
	case *ast.MapType:
		k, err := l.formatTypeRef(pkg, pf, t.Key, active)
		if err != nil {
			return "", err
		}
		v, err := l.formatTypeRef(pkg, pf, t.Value, active)
		return "map[" + k + "]" + v, err
	case *ast.Ellipsis:
		elem, err := l.formatTypeRef(pkg, pf, t.Elt, active)
		return "..." + elem, err
	case *ast.FuncType:
		return l.formatFuncType(pkg, pf, t, active)
	case *ast.StructType:
		return l.formatStructInline(pkg, pf, t, active)
	case *ast.InterfaceType:
		return l.formatInterfaceInline(pkg, pf, t, active)
	case *ast.ChanType:
		elem, err := l.formatTypeRef(pkg, pf, t.Value, active)
		return "chan " + elem, err
	case *ast.IndexExpr:
		x, err := l.formatTypeRef(pkg, pf, t.X, active)
		if err != nil {
			return "", err
		}
		idx, err := l.formatTypeRef(pkg, pf, t.Index, active)
		if err != nil {
			return "", err
		}
		return x + "[" + idx + "]", nil
	case *ast.IndexListExpr:
		x, err := l.formatTypeRef(pkg, pf, t.X, active)
		if err != nil {
			return "", err
		}
		var args []string
		for _, a := range t.Indices {
			as, err := l.formatTypeRef(pkg, pf, a, active)
			if err != nil {
				return "", err
			}
			args = append(args, as)
		}
		return x + "[" + strings.Join(args, ", ") + "]", nil
	default:
		return "", fmt.Errorf("unsupported type expr %T", expr)
	}
}

func (l *loader) formatNamedRef(pkg *parsedPkg, name string, active map[string]bool) (string, error) {
	// Resolve alias first so canonical target is checked against modapiAlias.
	defPkg, defTD, err := l.resolveNamedType(pkg, nil, name)
	if err != nil {
		return pkg.importPath + "." + name, nil
	}
	defName := name
	for dn, dtd := range defPkg.types {
		if dtd == defTD {
			defName = dn
			break
		}
	}
	key := defPkg.importPath + "." + defName
	if alias, ok := l.modapiAlias[key]; ok {
		return "modapi." + alias, nil
	}
	if shouldExpandType(defPkg.importPath, defName) && !active[key] {
		active[key] = true
		defer delete(active, key)
		return l.formatTypeRef(defPkg, defTD.file, defTD.expr, active)
	}
	rel := strings.TrimPrefix(defPkg.importPath, "rimworld-go/")
	return rel + "." + defName, nil
}

func (l *loader) formatFuncType(pkg *parsedPkg, pf *parsedFile, ft *ast.FuncType, active map[string]bool) (string, error) {
	params, err := l.formatFieldListTypes(pkg, pf, ft.Params, active)
	if err != nil {
		return "", err
	}
	results, err := l.formatFieldListTypes(pkg, pf, ft.Results, active)
	if err != nil {
		return "", err
	}
	sig := "func(" + strings.Join(params, ", ") + ")"
	if len(results) == 1 {
		sig += " " + results[0]
	} else if len(results) > 1 {
		sig += " (" + strings.Join(results, ", ") + ")"
	}
	return sig, nil
}

func (l *loader) formatFieldListTypes(pkg *parsedPkg, pf *parsedFile, fl *ast.FieldList, active map[string]bool) ([]string, error) {
	if fl == nil {
		return nil, nil
	}
	var out []string
	for _, f := range fl.List {
		ft, err := l.formatTypeRef(pkg, pf, f.Type, active)
		if err != nil {
			return nil, err
		}
		n := len(f.Names)
		if n == 0 {
			n = 1
		}
		for range n {
			out = append(out, ft)
		}
	}
	return out, nil
}

func (l *loader) formatStructInline(pkg *parsedPkg, pf *parsedFile, st *ast.StructType, active map[string]bool) (string, error) {
	fields, err := l.structFields(pkg, pf, st, active)
	if err != nil {
		return "", err
	}
	return "struct{" + strings.Join(fields, "; ") + "}", nil
}

func (l *loader) structFields(pkg *parsedPkg, pf *parsedFile, st *ast.StructType, active map[string]bool) ([]string, error) {
	var out []string
	if st.Fields == nil {
		return out, nil
	}
	for _, f := range st.Fields.List {
		tag := ""
		if f.Tag != nil {
			tag = " " + f.Tag.Value
		}
		ft, err := l.formatTypeRef(pkg, pf, f.Type, active)
		if err != nil {
			return nil, err
		}
		if len(f.Names) == 0 {
			// Embedded field: keep embedded type representation and tag.
			out = append(out, "<embed> "+ft+tag)
			continue
		}
		for _, id := range f.Names {
			if !ast.IsExported(id.Name) {
				continue
			}
			out = append(out, id.Name+" "+ft+tag)
		}
	}
	return out, nil
}

func (l *loader) formatInterfaceInline(pkg *parsedPkg, pf *parsedFile, it *ast.InterfaceType, active map[string]bool) (string, error) {
	methods, err := l.interfaceMembers(pkg, pf, it, active)
	if err != nil {
		return "", err
	}
	return "interface{" + strings.Join(methods, "; ") + "}", nil
}

func (l *loader) interfaceMembers(pkg *parsedPkg, pf *parsedFile, it *ast.InterfaceType, active map[string]bool) ([]string, error) {
	var out []string
	if it.Methods == nil {
		return out, nil
	}
	for _, m := range it.Methods.List {
		if len(m.Names) == 0 {
			ft, err := l.formatTypeRef(pkg, pf, m.Type, active)
			if err != nil {
				return nil, err
			}
			out = append(out, "<embed> "+ft)
			continue
		}
		ft, err := l.formatTypeRef(pkg, pf, m.Type, active)
		if err != nil {
			return nil, err
		}
		for _, id := range m.Names {
			if !ast.IsExported(id.Name) {
				continue
			}
			out = append(out, id.Name+" "+ft)
		}
	}
	slices.Sort(out)
	return out, nil
}

// Dump parses modapiDir (resolving rimworld-go/... imports under roots) and
// returns the canonical contract dump text.
func Dump(roots []string, modapiDir string) (string, error) {
	l := newLoader(roots)
	modapiPkg, err := l.loadDir("rimworld-go/pkg/modapi", modapiDir)
	if err != nil {
		return "", err
	}
	if err := l.buildModapiAliasMap(modapiPkg); err != nil {
		return "", err
	}

	var b strings.Builder

	// 1. Exported constants (non-CommandKind) and CommandKinds.
	constNames := make([]string, 0, len(modapiPkg.consts))
	for n := range modapiPkg.consts {
		if ast.IsExported(n) {
			constNames = append(constNames, n)
		}
	}
	sort.Strings(constNames)

	var normalConsts []string
	var stableCmds []string
	var movedCmds []string
	for _, n := range constNames {
		v, err := l.evalConst(modapiPkg, n)
		if err != nil {
			return "", fmt.Errorf("const %s: %w", n, err)
		}
		if v.isCmdKind {
			iv, ok := v.intValue()
			if ok && iv < 176 {
				stableCmds = append(stableCmds, fmt.Sprintf("cmd %s = %d", n, iv))
			} else {
				movedCmds = append(movedCmds, fmt.Sprintf("cmd %s (>=176)", n))
			}
			continue
		}
		normalConsts = append(normalConsts, fmt.Sprintf("const %s = %s", n, v.String()))
	}

	b.WriteString("=== CONSTANTS ===\n")
	for _, line := range normalConsts {
		b.WriteString(line + "\n")
	}

	b.WriteString("\n=== COMMAND KINDS (<176) ===\n")
	for _, line := range stableCmds {
		b.WriteString(line + "\n")
	}

	b.WriteString("\n=== COMMAND KINDS (>=176) ===\n")
	for _, line := range movedCmds {
		b.WriteString(line + "\n")
	}

	// 2. Exported types (resolved to their underlying definition).
	typeNames := make([]string, 0, len(modapiPkg.types))
	for n := range modapiPkg.types {
		if ast.IsExported(n) {
			typeNames = append(typeNames, n)
		}
	}
	sort.Strings(typeNames)

	b.WriteString("\n=== TYPES ===\n")
	for _, n := range typeNames {
		td := modapiPkg.types[n]
		defPkg := modapiPkg
		defTD := td
		if td.alias {
			var err error
			defPkg, defTD, err = l.resolveNamedType(modapiPkg, td.file, n)
			if err != nil {
				return "", fmt.Errorf("type %s: %w", n, err)
			}
		}
		active := map[string]bool{}
		switch ut := defTD.expr.(type) {
		case *ast.StructType:
			fields, err := l.structFields(defPkg, defTD.file, ut, active)
			if err != nil {
				return "", fmt.Errorf("struct %s: %w", n, err)
			}
			fmt.Fprintf(&b, "type %s struct {\n", n)
			for _, f := range fields {
				fmt.Fprintf(&b, "  %s\n", f)
			}
			b.WriteString("}\n")
		case *ast.InterfaceType:
			members, err := l.interfaceMembers(defPkg, defTD.file, ut, active)
			if err != nil {
				return "", fmt.Errorf("interface %s: %w", n, err)
			}
			fmt.Fprintf(&b, "type %s interface {\n", n)
			for _, m := range members {
				fmt.Fprintf(&b, "  %s\n", m)
			}
			b.WriteString("}\n")
		default:
			ft, err := l.formatTypeRef(defPkg, defTD.file, defTD.expr, active)
			if err != nil {
				return "", fmt.Errorf("type %s: %w", n, err)
			}
			fmt.Fprintf(&b, "type %s %s\n", n, ft)
		}
	}

	// 3. Exported functions.
	funcNames := make([]string, 0, len(modapiPkg.funcs))
	for n := range modapiPkg.funcs {
		if ast.IsExported(n) {
			funcNames = append(funcNames, n)
		}
	}
	sort.Strings(funcNames)

	b.WriteString("\n=== FUNCS ===\n")
	for _, n := range funcNames {
		fn := modapiPkg.funcs[n]
		pf := modapiPkg.funcFiles[n]
		sig, err := l.formatFuncType(modapiPkg, pf, fn.Type, map[string]bool{})
		if err != nil {
			return "", fmt.Errorf("func %s: %w", n, err)
		}
		fmt.Fprintf(&b, "func %s %s\n", n, strings.TrimPrefix(sig, "func"))
	}

	// 4. Exported vars.
	varNames := make([]string, 0, len(modapiPkg.vars))
	for n := range modapiPkg.vars {
		if ast.IsExported(n) {
			varNames = append(varNames, n)
		}
	}
	sort.Strings(varNames)
	if len(varNames) > 0 {
		b.WriteString("\n=== VARS ===\n")
		for _, n := range varNames {
			v := modapiPkg.vars[n]
			ts := "<inferred>"
			if v.spec.Type != nil {
				var err error
				ts, err = l.formatTypeRef(modapiPkg, v.file, v.spec.Type, map[string]bool{})
				if err != nil {
					return "", fmt.Errorf("var %s: %w", n, err)
				}
			}
			fmt.Fprintf(&b, "var %s %s\n", n, ts)
		}
	}

	return b.String(), nil
}
