package domain_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

const (
	testImageImageA = "https://example.com/a.qcow2"
	testImageImageB = "https://example.com/b.qcow2"
)

func testDisk() domain.Disk {
	return domain.Disk{
		Name:        "disk-1",
		Size:        0,
		Format:      "",
		Dir:         "",
		Instance:    "",
		InstanceDir: "",
		MountPoint:  "",
		FSType:      "",
	}
}

func TestDiskInUse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		disk domain.Disk
		want bool
	}{
		{name: "not in use", disk: testDisk(), want: false},
		{name: "in use", disk: withInstance(testDisk()), want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := test.disk.InUse(); got != test.want {
				t.Errorf("InUse() = %v, want %v", got, test.want)
			}
		})
	}
}

func withInstance(disk domain.Disk) domain.Disk {
	disk.Instance = "instance-1"

	return disk
}

func templateLocations(t *testing.T, images []domain.TemplateImage, want []string) {
	t.Helper()

	assertImageLocations(t, domain.Template{Images: images}.ImageLocations(), want)
}

func viewLocations(t *testing.T, images []domain.Image, want []string) {
	t.Helper()

	assertImageLocations(t, domain.InstanceConfigView{
		Images:          images,
		User:            nil,
		Plain:           nil,
		Mounts:          nil,
		PortForwards:    nil,
		AdditionalDisks: nil,
	}.ImageLocations(), want)
}

func TestTemplateImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		templateLocations(t, nil, []string{})
	})

	t.Run("all locations", func(t *testing.T) {
		t.Parallel()

		templateLocations(t, []domain.TemplateImage{
			{Location: testImageImageA, Arch: "", Digest: "", Variant: "", ArchVariant: ""},
			{Location: testImageImageB, Arch: "", Digest: "", Variant: "", ArchVariant: ""},
		}, []string{testImageImageA, testImageImageB})
	})

	t.Run("skips empty locations", func(t *testing.T) {
		t.Parallel()

		templateLocations(t, []domain.TemplateImage{
			{Location: "", Arch: "", Digest: "", Variant: "", ArchVariant: ""},
			{Location: testImageImageB, Arch: "", Digest: "", Variant: "", ArchVariant: ""},
		}, []string{testImageImageB})
	})
}

func TestInstanceConfigViewImageLocations(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("empty", func(t *testing.T) {
		t.Parallel()

		viewLocations(t, nil, []string{})
	})

	t.Run("all locations", func(t *testing.T) {
		t.Parallel()

		viewLocations(t, []domain.Image{
			{Location: testImageImageA, Arch: ""},
			{Location: testImageImageB, Arch: ""},
		}, []string{testImageImageA, testImageImageB})
	})

	t.Run("skips empty locations", func(t *testing.T) {
		t.Parallel()

		viewLocations(t, []domain.Image{
			{Location: "", Arch: ""},
			{Location: testImageImageB, Arch: ""},
		}, []string{testImageImageB})
	})
}

func assertImageLocations(t *testing.T, got, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("ImageLocations() length = %d, want %d", len(got), len(want))
	}

	for i, want := range want {
		if got[i] != want {
			t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], want)
		}
	}
}
