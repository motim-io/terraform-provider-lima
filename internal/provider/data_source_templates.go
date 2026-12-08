package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// templateOutputModel holds one template in the lima_templates data source.
type templateOutputModel struct {
	Name         string `tfsdk:"name"`
	Location     string `tfsdk:"location"`
	MovingTarget bool   `tfsdk:"moving_target"`
}

// templatesModel holds the state of the lima_templates data source. It
// mirrors the full schema 1:1 (State.Set marshals against the whole schema),
// echoing the input attributes back alongside the computed ones.
type templatesModel struct {
	NamePrefix      types.String          `tfsdk:"name_prefix"`
	IncludeInternal types.Bool            `tfsdk:"include_internal"`
	Templates       []templateOutputModel `tfsdk:"templates"`
	Count           int                   `tfsdk:"total_count"`
	Host            types.String          `tfsdk:"host"`
}

// templatesConfigModel decodes the lima_templates data source configuration.
// It mirrors the full schema 1:1 — the framework's Config.Get hard-fails on a
// struct/attribute mismatch — so it carries the computed fields too, exactly
// as the other data source config models do. Only Host, NamePrefix and
// IncludeInternal drive the read.
type templatesConfigModel struct {
	NamePrefix      types.String `tfsdk:"name_prefix"`
	IncludeInternal types.Bool   `tfsdk:"include_internal"`
	Templates       types.List   `tfsdk:"templates"`
	Count           types.Int64  `tfsdk:"total_count"`
	Host            types.String `tfsdk:"host"`
}

// templatesDataSource implements the lima_templates data source.
type templatesDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *templatesDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_templates"
}

// Schema defines the templates attributes.
func (d *templatesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns the Lima template catalogue with moving-target classification.",
		Attributes: map[string]schema.Attribute{
			attrHost: schema.StringAttribute{
				Optional:    true,
				Description: hostQueryDescription,
			},
			attrNamePrefix: schema.StringAttribute{
				Optional:    true,
				Description: "Only include templates whose name starts with this prefix.",
			},
			attrIncludeInternal: schema.BoolAttribute{
				Optional: true,
				Description: "Include Lima's internal templates (names starting with `_`). " +
					"Defaults to false.",
			},
			attrTotalCount: schema.Int64Attribute{
				Computed:    true,
				Description: "Number of templates returned.",
			},
			attrTemplates: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Lima templates on the host.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						attrName: schema.StringAttribute{
							Computed:    true,
							Description: "Template name (e.g. `ubuntu-24.04`).",
						},
						attrLocation: schema.StringAttribute{
							Computed:    true,
							Description: "Template file location.",
						},
						attrMovingTarget: schema.BoolAttribute{
							Computed: true,
							Description: "True when the template is a moving target: a bare name " +
								"(e.g. `ubuntu`) that Lima updates over time. Prefer a versioned " +
								"sibling (e.g. `ubuntu-24.04`) for reproducible plans.",
						},
					},
				},
			},
		},
	}
}

// Configure receives the provider-configured client.
func (d *templatesDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reads the live template catalogue and classifies moving targets.
func (d *templatesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var cfg templatesConfigModel

	diags := req.Config.Get(ctx, &cfg)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, err := d.client.ForHost(hostFromModel(cfg.Host))
	if err != nil {
		resp.Diagnostics.AddError("Invalid Host", unknownHostRemedy(err, false))

		return
	}

	info, err := services.Host.Info(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to List Templates", err.Error())

		return
	}

	var model templatesModel

	model.NamePrefix = cfg.NamePrefix
	model.IncludeInternal = cfg.IncludeInternal
	model.Host = cfg.Host
	model.Templates = templateRows(info, movingTargetNames(info.Templates),
		!cfg.IncludeInternal.IsNull() && cfg.IncludeInternal.ValueBool(), cfg.NamePrefix.ValueString())
	model.Count = len(model.Templates)

	resp.State.Set(ctx, &model)
}

// templateRows filters the catalogue (internal entries unless includeInternal,
// then the name prefix) and maps each survivor to its output row. The moving
// classification is computed over the FULL catalogue before filtering, so a
// row's flag never depends on which rows the filters kept.
func templateRows(info domain.HostInfo, moving map[string]bool, includeInternal bool, prefix string,
) []templateOutputModel {
	rows := make([]templateOutputModel, 0, len(info.Templates))

	for _, tmpl := range info.Templates {
		if strings.HasPrefix(tmpl.Name, internalTemplatePrefix) && !includeInternal {
			continue
		}

		if prefix != "" && !strings.HasPrefix(tmpl.Name, prefix) {
			continue
		}

		rows = append(rows, templateOutputModel{
			Name:         tmpl.Name,
			Location:     tmpl.Location,
			MovingTarget: moving[tmpl.Name],
		})
	}

	return rows
}
