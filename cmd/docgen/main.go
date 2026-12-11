// Command docgen injects the schema-derived mutability tables into the
// generated docs pages. Run by `make docs` after tfplugindocs.
package main

import (
	"fmt"
	"os"

	"github.com/motim/terraform-provider-lima/internal/docgen"
)

func main() {
	err := docgen.Run("docs")
	if err != nil {
		fmt.Fprintln(os.Stderr, "docgen:", err)
		os.Exit(1)
	}
}
