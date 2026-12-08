package provider

import (
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// qualifyResourceID builds the host-qualified resource ID <host>/<name>
// stored in state for every host, local included.
func qualifyResourceID(host, name string) string {
	return host + "/" + name
}

// splitResourceID splits a host-qualified resource ID at its first "/".
// Resource names never contain "/", so everything after the first slash is
// the name; both parts must be present and non-empty.
func splitResourceID(id string) (string, string, error) {
	host, name, found := strings.Cut(id, "/")
	if !found || host == "" || name == "" {
		return "", "", fmt.Errorf("%w %q: expected <host>/<name>", errInvalidResourceID, id)
	}

	return host, name, nil
}

// splitSnapshotImportID splits a snapshot import ID into exactly three
// non-empty parts: <host>/<instance>/<tag>.
func splitSnapshotImportID(id string) (string, string, string, error) {
	parts := strings.Split(id, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", "", "", fmt.Errorf("%w %q: expected <host>/<instance>/<tag>",
			errInvalidSnapshotImport, id)
	}

	return parts[0], parts[1], parts[2], nil
}

// hostFromModel resolves a resource's host attribute to a host name. Null
// and unknown values mean the implicit local host.
func hostFromModel(host types.String) string {
	if host.IsNull() || host.IsUnknown() {
		return localHostName
	}

	return host.ValueString()
}
