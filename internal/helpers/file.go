package helpers

import "os"

// FileExists reports whether path exists and is a regular file or a
// directory. Any stat failure — a missing path, a path component that is a
// regular file, a dangling symlink — reports false. Shared by the lima
// config router (local template resolution) and the provider (local
// template validation) so both agree on what "the template exists" means.
func FileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.Mode().IsRegular() || info.IsDir()
}
