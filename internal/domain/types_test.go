package domain_test

import (
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

func TestDiskInUse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		disk domain.Disk
		want bool
	}{
		{
			name: "not in use",
			disk: domain.Disk{Name: "disk-1"},
			want: false,
		},
		{
			name: "in use",
			disk: domain.Disk{Name: "disk-1", Instance: "instance-1"},
			want: true,
		},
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

func TestTemplateImageLocations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		template domain.Template
		want     []string
	}{
		{
			name:     "empty",
			template: domain.Template{},
			want:     []string{},
		},
		{
			name: "all locations",
			template: domain.Template{
				Images: []domain.TemplateImage{
					{Location: "https://example.com/a.qcow2"},
					{Location: "https://example.com/b.qcow2"},
				},
			},
			want: []string{"https://example.com/a.qcow2", "https://example.com/b.qcow2"},
		},
		{
			name: "skips empty locations",
			template: domain.Template{
				Images: []domain.TemplateImage{
					{Location: ""},
					{Location: "https://example.com/b.qcow2"},
				},
			},
			want: []string{"https://example.com/b.qcow2"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := test.template.ImageLocations()
			if len(got) != len(test.want) {
				t.Fatalf("ImageLocations() length = %d, want %d", len(got), len(test.want))
			}

			for i, want := range test.want {
				if got[i] != want {
					t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], want)
				}
			}
		})
	}
}

func TestInstanceConfigViewImageLocations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		view  domain.InstanceConfigView
		want  []string
	}{
		{
			name: "empty",
			view: domain.InstanceConfigView{},
			want: []string{},
		},
		{
			name: "all locations",
			view: domain.InstanceConfigView{
				Images: []domain.Image{
					{Location: "https://example.com/a.qcow2"},
					{Location: "https://example.com/b.qcow2"},
				},
			},
			want: []string{"https://example.com/a.qcow2", "https://example.com/b.qcow2"},
		},
		{
			name: "skips empty locations",
			view: domain.InstanceConfigView{
				Images: []domain.Image{
					{Location: ""},
					{Location: "https://example.com/b.qcow2"},
				},
			},
			want: []string{"https://example.com/b.qcow2"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := test.view.ImageLocations()
			if len(got) != len(test.want) {
				t.Fatalf("ImageLocations() length = %d, want %d", len(got), len(test.want))
			}

			for i, want := range test.want {
				if got[i] != want {
					t.Errorf("ImageLocations()[%d] = %q, want %q", i, got[i], want)
				}
			}
		})
	}
}
