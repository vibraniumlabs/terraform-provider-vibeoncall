package provider

import (
	"context"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/vibraniumlabs/terraform-provider-vibeoncall/internal/client"
)

var _ resource.ResourceWithImportState = &MaintenanceTemplateResource{}

type MaintenanceTemplateResource struct {
	client *client.ClientWithResponses
}

func NewMaintenanceTemplateResource() resource.Resource {
	return &MaintenanceTemplateResource{}
}

type maintenanceTemplateModel struct {
	ID              types.String                          `tfsdk:"id"`
	Name            types.String                          `tfsdk:"name"`
	Description     types.String                          `tfsdk:"description"`
	TeamID          types.String                          `tfsdk:"team_id"`
	ConditionGroups []conditionGroupModel[conditionModel] `tfsdk:"condition_groups"`
}

func (r *MaintenanceTemplateResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_maintenance_template"
}

func (r *MaintenanceTemplateResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Saves the team scope and alert conditions for reuse in maintenance windows. Each window copies these settings at creation. Later template edits apply only to new windows.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric maintenance template ID. Use it as `template_id` on a maintenance window.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Template name.",
				Required:            true,
				Validators:          []validator.String{utf16LengthAtMost(64), noSurroundingWhitespace},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Template description. Remove the argument to clear it.",
				Optional:            true,
				Validators:          []validator.String{utf16LengthAtMost(512), noSurroundingWhitespace},
			},
			"team_id": schema.StringAttribute{
				MarkdownDescription: "Numeric ID of the team whose alerts the template covers. Omit to cover every team.",
				Optional:            true,
				Validators:          []validator.String{int32NumericID},
			},
			"condition_groups": conditionGroupsAttribute("Limits which alerts a window created from this template covers. An alert matches if it matches any group. Omit to cover every alert in scope.", conditionAttributes()),
		},
	}
}

func (r *MaintenanceTemplateResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *MaintenanceTemplateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan maintenanceTemplateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	conditions, operator, err := conditionGroupsToAPI(plan.ConditionGroups)
	if err != nil {
		resp.Diagnostics.AddError("Invalid condition_groups", err.Error())
		return
	}
	res, err := r.client.CreateMaintenanceTemplateWithResponse(ctx, client.CreateMaintenanceTemplateJSONRequestBody{
		Name:                      plan.Name.ValueString(),
		Description:               nullableString(plan.Description),
		TeamId:                    nullableID[int32](plan.TeamID),
		Conditions:                nullableConditions(conditions),
		ConditionsLogicalOperator: nullableOperator[client.CreateMaintenanceTemplateRequestConditionsLogicalOperator](operator),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create maintenance template failed", err.Error())
		return
	}
	if res.JSON201 == nil {
		resp.Diagnostics.AddError("Create maintenance template failed", apiError(res.StatusCode(), res.Body))
		return
	}
	resp.Diagnostics.Append(plan.readTemplate(&res.JSON201.MaintenanceTemplate)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *MaintenanceTemplateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state maintenanceTemplateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := int32ID(state.ID, "id", &resp.Diagnostics)
	if !ok {
		return
	}
	res, err := r.client.GetMaintenanceTemplateWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Read maintenance template failed", err.Error())
		return
	}
	if res.StatusCode() == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if res.JSON200 == nil {
		resp.Diagnostics.AddError("Read maintenance template failed", apiError(res.StatusCode(), res.Body))
		return
	}
	resp.Diagnostics.Append(state.readTemplate(&res.JSON200.MaintenanceTemplate)...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	}
}

func (r *MaintenanceTemplateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan maintenanceTemplateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := int32ID(plan.ID, "id", &resp.Diagnostics)
	if !ok {
		return
	}
	conditions, operator, err := conditionGroupsToAPI(plan.ConditionGroups)
	if err != nil {
		resp.Diagnostics.AddError("Invalid condition_groups", err.Error())
		return
	}
	res, err := r.client.UpdateMaintenanceTemplateWithResponse(ctx, id, client.UpdateMaintenanceTemplateJSONRequestBody{
		Name:                      plan.Name.ValueStringPointer(),
		Description:               nullableString(plan.Description),
		TeamId:                    nullableID[int32](plan.TeamID),
		Conditions:                nullableConditions(conditions),
		ConditionsLogicalOperator: nullableOperator[client.UpdateMaintenanceTemplateRequestConditionsLogicalOperator](operator),
	})
	if err != nil {
		resp.Diagnostics.AddError("Update maintenance template failed", err.Error())
		return
	}
	if res.JSON200 == nil {
		resp.Diagnostics.AddError("Update maintenance template failed", apiError(res.StatusCode(), res.Body))
		return
	}
	resp.Diagnostics.Append(plan.readTemplate(&res.JSON200.MaintenanceTemplate)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *MaintenanceTemplateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state maintenanceTemplateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := int32ID(state.ID, "id", &resp.Diagnostics)
	if !ok {
		return
	}
	res, err := r.client.DeleteMaintenanceTemplateWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Delete maintenance template failed", err.Error())
		return
	}
	if res.StatusCode() != http.StatusNoContent && res.StatusCode() != http.StatusNotFound {
		resp.Diagnostics.AddError("Delete maintenance template failed", apiError(res.StatusCode(), res.Body))
	}
}

func (r *MaintenanceTemplateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !isNumericID(req.ID) {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected a numeric maintenance template ID, got %q.", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (m *maintenanceTemplateModel) readTemplate(t *client.MaintenanceTemplate) diag.Diagnostics {
	m.ID = itoa(int(t.Id))
	m.Name = types.StringValue(t.Name)
	m.Description = stringFromNullable(t.Description)
	m.TeamID = idFromNullable(t.TeamId)
	conditions, _ := t.Conditions.Get()
	operator, _ := t.ConditionsLogicalOperator.Get()
	groups, err := conditionGroupsFromAPI(conditions, string(operator))
	var diags diag.Diagnostics
	if err != nil {
		diags.AddError("Unsupported maintenance template conditions", fmt.Sprintf("Maintenance template %d: %s.", t.Id, err))
		return diags
	}
	m.ConditionGroups = groups
	return diags
}
