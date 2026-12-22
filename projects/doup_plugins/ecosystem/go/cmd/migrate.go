package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

func (u *update) migrated(f *manifest, pkg string) (string, error) {
	old := u.group.Name
	if !within(pkg, old) || owner(f.mod, pkg) != old {
		return pkg, nil
	}
	for _, w := range f.works {
		for name := range w.members {
			if len(name) > len(old) && within(pkg, name) {
				return pkg, nil
			}
		}
	}
	tail := strings.TrimPrefix(pkg, old)
	if tail != "" {
		first, _, _ := strings.Cut(tail[1:], "/")
		if _, major, ok := module.SplitPathVersion(old + "/" + first); ok && major != "" {
			return "", sdk.NewError(sdk.ErrUnsupported, "ambiguous module ownership for "+pkg, nil)
		}
	}
	dest := u.target.Path + tail
	if !slices.Contains(u.imports[f], dest) {
		u.imports[f] = append(u.imports[f], dest)
	}
	return dest, nil
}

func (u *update) rewrite(f *manifest, name string, data []byte) ([]byte, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, name, data, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return nil, sdk.NewError(sdk.ErrUnsupported, "cannot parse imports in "+name, err)
	}
	var edits []edit
	for _, imp := range file.Imports {
		pkg, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrUnsupported, "invalid import in "+name, err)
		}
		dest, err := u.migrated(f, pkg)
		if err != nil {
			return nil, sdk.NewError(sdk.ErrUnsupported, "cannot migrate "+name, err)
		}
		if dest == pkg {
			continue
		}
		if ast.IsGenerated(file) {
			return nil, sdk.NewError(sdk.ErrUnsupported, "generated import in "+name, nil)
		}
		quote := imp.Path.Value[:1]
		edits = append(
			edits,
			edit{
				set.PositionFor(imp.Path.Pos(), false).Offset,
				set.PositionFor(imp.Path.End(), false).Offset,
				quote + dest + quote,
			},
		)
	}
	if len(edits) == 0 {
		return nil, nil
	}
	return edited(data, edits), nil
}

func (u *update) migrate(f *manifest) error {
	root := os.DirFS(workspace)
	dir := path.Dir(f.name)
	err := fs.WalkDir(root, dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "reading "+name, err)
		}
		if entry.IsDir() {
			if name == dir {
				return nil
			}
			if entry.Name() == ".git" || entry.Name() == "vendor" {
				return fs.SkipDir
			}
			if _, err := fs.Stat(root, path.Join(name, "go.mod")); err == nil {
				return fs.SkipDir
			} else if !os.IsNotExist(err) {
				return sdk.NewError(sdk.ErrIo, "checking "+name, err)
			}
			return nil
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".go") {
			return nil
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return sdk.NewError(sdk.ErrIo, "reading "+name, err)
		}
		changed, err := u.rewrite(f, name, data)
		if err != nil {
			return err
		}
		if changed != nil {
			u.edits[name] = changed
		}
		return nil
	})
	if err != nil {
		return err
	}
	var changes []edit
	for _, tool := range f.mod.Tool {
		dest, err := u.migrated(f, tool.Path)
		if err != nil {
			return sdk.NewError(sdk.ErrUnsupported, "cannot migrate tool in "+f.name, err)
		}
		if dest != tool.Path {
			changes = append(changes, replaceToken(tool.Syntax, modfile.AutoQuote(dest)))
		}
	}
	for _, req := range f.mod.Require {
		switch req.Mod.Path {
		case u.target.Path:
			// Never lower than the target, the existing destination merges into the migrated line.
			changes = append(changes, dropLine(f.data, req.Syntax))
		case u.group.Name:
			version := replaceToken(req.Syntax, u.target.Version)
			changes = append(
				changes,
				version,
				precedingToken(f.data, req.Syntax, version.start, modfile.AutoQuote(u.target.Path)),
			)
		}
	}
	u.edits[f.name] = edited(f.data, changes)
	return nil
}

// The token before the one starting at next, on the same line.
func precedingToken(data []byte, line *modfile.Line, next int, value string) edit {
	end := next
	for end > line.Start.Byte && (data[end-1] == ' ' || data[end-1] == '\t') {
		end--
	}
	return edit{end - len(line.Token[len(line.Token)-2]), end, value}
}
