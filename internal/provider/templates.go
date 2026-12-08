package provider

import (
	"regexp"
	"strings"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// versionedNamePattern matches catalogue names that pin a version: the base
// is everything before the LAST dash, and the suffix is digits and dots
// (ubuntu-24.04, centos-stream-9, experimental/almalinux-kitten-10).
var versionedNamePattern = regexp.MustCompile(`^(.+)-[\d.]+$`)

// internalTemplatePrefix marks Lima's internal catalogue entries
// (_default/*, _images/*); they are hidden from listings by default and
// never count as moving-target evidence.
const internalTemplatePrefix = "_"

// templateRefPrefix marks Lima catalogue references (template:ubuntu),
// mirroring the convention in Lima's config router resolveTemplate.
const templateRefPrefix = "template:"

// movingTargetNames returns the set of public catalogue names that are
// moving targets: bare names with a public versioned sibling (X plus
// X-<digits/dots>). Internal (`_`-prefixed) names are never flagged and
// never count as sibling evidence, so a bare name whose only versioned
// sibling is internal stays unflagged.
func movingTargetNames(catalogue []domain.TemplateInfo) map[string]bool {
	public := make(map[string]bool, len(catalogue))

	for _, tmpl := range catalogue {
		if !strings.HasPrefix(tmpl.Name, internalTemplatePrefix) {
			public[tmpl.Name] = true
		}
	}

	moving := make(map[string]bool)

	for name := range public {
		match := versionedNamePattern.FindStringSubmatch(name)
		if match != nil && public[match[1]] {
			moving[match[1]] = true
		}
	}

	return moving
}

// versionedSiblings returns the public catalogue names that pin a version of
// name (name-<digits/dots>), in catalogue order. Internal names are excluded.
func versionedSiblings(name string, catalogue []domain.TemplateInfo) []string {
	var siblings []string

	for _, tmpl := range catalogue {
		if strings.HasPrefix(tmpl.Name, internalTemplatePrefix) {
			continue
		}

		match := versionedNamePattern.FindStringSubmatch(tmpl.Name)
		if match != nil && match[1] == name {
			siblings = append(siblings, tmpl.Name)
		}
	}

	return siblings
}
