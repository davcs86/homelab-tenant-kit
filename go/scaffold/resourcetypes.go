package scaffold

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
)

// accessTableFile is the file protoc-gen-tenantkit writes per package: its Methods are the package's access rules.
const accessTableFile = "permissions.gen.go"

// resourceTypeProblems names each role RolesFile gives a permission that a method of a deny_as_not_found resource
// type uses, among the kit's methods and those of the access tables under gen/ (spec 2026-12-09 §6.9). A roles file
// that does not load is serve's refusal, not this one's.
func resourceTypeProblems(dir string) []string {
	rs, err := acl.LoadRoles(os.DirFS(dir), RolesFile)
	if err != nil {
		return nil
	}
	var uses []acl.MethodUse
	for _, rule := range identityv1.Methods {
		uses = append(uses, acl.MethodUse{Permission: rule.Permission, ResourceType: rule.ResourceType})
	}
	var out []string
	err = filepath.WalkDir(filepath.Join(dir, "gen"), func(path string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && path == filepath.Join(dir, "gen"):
			return fs.SkipDir
		case err != nil:
			return err
		case d.IsDir() || d.Name() != accessTableFile:
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		u, err := accessTableUses(path, rel)
		if err != nil {
			out = append(out, fmt.Sprintf("%s: cannot read the access table: %v", rel, err))
		}
		uses = append(uses, u...)
		return nil
	})
	if err != nil {
		out = append(out, fmt.Sprintf("gen: %v", err))
	}
	for _, p := range rs.ResourceTypeProblems(uses) {
		out = append(out, RolesFile+": "+p)
	}
	return out
}

// accessTableUses reads the permission and resource type of each rule of a generated access table's Methods; errors
// name the file as rel.
func accessTableUses(path, rel string) ([]acl.MethodUse, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := parser.ParseFile(token.NewFileSet(), rel, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	consts := map[string]string{}
	var methods *ast.CompositeLit
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if i >= len(vs.Values) {
					break
				}
				switch {
				case gd.Tok == token.CONST:
					if s, ok := stringLit(vs.Values[i]); ok {
						consts[name.Name] = s
					}
				case gd.Tok == token.VAR && name.Name == "Methods":
					methods, _ = vs.Values[i].(*ast.CompositeLit)
				}
			}
		}
	}
	if methods == nil {
		return nil, errors.New("no Methods map")
	}
	var uses []acl.MethodUse
	for _, elt := range methods.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		rule, isLit := kv.Value.(*ast.CompositeLit)
		if !ok || !isLit {
			return nil, errors.New("a Methods entry is not a rule literal")
		}
		var u acl.MethodUse
		for _, field := range rule.Elts {
			fkv, ok := field.(*ast.KeyValueExpr)
			key, isIdent := fkv.Key.(*ast.Ident)
			if !ok || !isIdent {
				return nil, errors.New("a rule field is not keyed")
			}
			if !slices.Contains([]string{"Permission", "ResourceType"}, key.Name) {
				continue
			}
			v, ok := stringLit(fkv.Value)
			if id, isIdent := fkv.Value.(*ast.Ident); isIdent {
				v, ok = consts[id.Name]
			}
			if !ok {
				return nil, fmt.Errorf("the %s of a rule is not a string constant", key.Name)
			}
			if key.Name == "Permission" {
				u.Permission = v
			} else {
				u.ResourceType = v
			}
		}
		uses = append(uses, u)
	}
	return uses, nil
}

// stringLit is the value of a string literal expression.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}
