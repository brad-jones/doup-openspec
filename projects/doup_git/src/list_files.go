package src

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// ListFiles lists the regular files of the working tree at root that git sees, like `git ls-files --cached --others
// --exclude-standard`: tracked files, & untracked files not ignored by `.gitignore`, `.git/info/exclude` or the user's
// global excludes. Tracked files missing from the working tree, symlinks & submodules are left out. Paths are relative
// to root, use `/` & are sorted. It changes nothing.
//
// root is expected to be the top of a working tree, eg: DiscoverLocal's Root; from a subdir only its files are listed,
// relative to it. Fails with a NotARepoError when root is not inside a working tree.
func ListFiles(ctx context.Context, root string) (_ []string, err error) {
	ctx, end := startSpan(ctx, "list_files", attrDir.String(root))
	defer end(&err)
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve %q: %w", root, err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("list the files of a git repository: %w", err)
	}
	if !info.IsDir() {
		return nil, &NotARepoError{Path: root}
	}

	stdout, err := run(ctx, invocation{
		args: []string{"ls-files", "-z", "--cached", "--others", "--exclude-standard"},
		dir:  root,
	}, classifyNotARepo(root))
	if err != nil {
		return nil, err
	}

	files := []string{}
	seen := map[string]bool{}
	for _, entry := range bytes.Split(stdout, []byte{0}) {
		path := string(entry)
		// A file with merge conflicts is listed once per stage.
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, filepath.ToSlash(path))
	}
	slices.Sort(files)
	return files, nil
}
