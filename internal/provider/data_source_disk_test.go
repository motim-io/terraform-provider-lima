package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// diskDataSourceModelForTest decodes the lima_disk data source state; it
// mirrors the schema so the framework can convert every attribute.
type diskDataSourceModelForTest struct {
	Name         string       `tfsdk:"name"`
	Host         types.String `tfsdk:"host"`
	Size         string       `tfsdk:"size"`
	Format       string       `tfsdk:"format"`
	ActualFormat string       `tfsdk:"actual_format"`
	Dir          string       `tfsdk:"dir"`
	MountPoint   string       `tfsdk:"mount_point"`
	FSType       string       `tfsdk:"fs_type"`
	Instance     string       `tfsdk:"instance"`
}

// readDiskDataSource drives Read against attrs, fails on any diagnostic, and
// returns the decoded state model.
func readDiskDataSource(
	t *testing.T, dataSource datasource.DataSource, attrs map[string]any,
) diskDataSourceModelForTest {
	t.Helper()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), dataSourceReadRequest(t, dataSource, attrs), resp)

	for _, di := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", di.Summary(), di.Detail())
	}

	var model diskDataSourceModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	return model
}

func TestDiskDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	disk := baseDisk()

	svc := newFakeDiskService()
	svc.disks[diskName] = disk
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[7]()
	configureDataSource(t, dataSource, newDiskClient(svc))

	model := readDiskDataSource(t, dataSource, map[string]any{attrName: diskName})

	if model.Name != diskName {
		t.Errorf("name = %q, want %q", model.Name, diskName)
	}

	if model.Size != testSizeSmall {
		t.Errorf("size = %q, want %q", model.Size, testSizeSmall)
	}

	if model.Format != diskFormatQcow2 {
		t.Errorf("format = %q, want %q", model.Format, diskFormatQcow2)
	}

	if model.ActualFormat != diskFormatQcow2 {
		t.Errorf("actual_format = %q, want %q", model.ActualFormat, diskFormatQcow2)
	}

	if model.Dir != disk.Dir {
		t.Errorf("dir = %q, want %q", model.Dir, disk.Dir)
	}

	if model.MountPoint != diskMount {
		t.Errorf("mount_point = %q, want %q", model.MountPoint, diskMount)
	}

	if model.FSType != diskFS {
		t.Errorf("fs_type = %q, want %q", model.FSType, diskFS)
	}

	if model.Instance != instanceName {
		t.Errorf("instance = %q, want %q", model.Instance, instanceName)
	}
}

func TestDiskDataSourceReadNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[7]()
	configureDataSource(t, dataSource, newDiskClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrName: diskName}), resp)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Disk Not Found")
}

func TestDiskDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.listErr = errFakeOp
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[7]()
	configureDataSource(t, dataSource, newDiskClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrName: diskName}), resp)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Read Disk")
}

func TestDiskDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[7]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrName: diskName}), resp)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Provider Not Configured")
}

func TestDiskDataSourceReadUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[7]()
	configureDataSource(t, dataSource, newDiskClient(newFakeDiskService()))

	assertDataSourceUnknownHost(t, dataSource)
}

func TestDiskDataSourceReadDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[7]()
	configureDataSource(t, dataSource, newDiskClient(newFakeDiskService()))

	assertDataSourceDecodeError(t, dataSource)
}
