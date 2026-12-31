package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/oapi-codegen/nullable"

	"github.com/vibraniumlabs/terraform-provider-vibeoncall/internal/client"
)

var (
	_ resource.Resource                   = &AlertSourceResource{}
	_ resource.ResourceWithImportState    = &AlertSourceResource{}
	_ resource.ResourceWithValidateConfig = &AlertSourceResource{}
)

func NewAlertSourceResource() resource.Resource {
	return &AlertSourceResource{}
}

type AlertSourceResource struct {
	client *client.ClientWithResponses
}

type AlertSourceResourceModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Type           types.String `tfsdk:"type"`
	TeamID         types.String `tfsdk:"team_id"`
	AlertRoutingID types.String `tfsdk:"alert_routing_id"`
	Deduplication  types.String `tfsdk:"deduplication"`
	TitleFrom      types.String `tfsdk:"title_from"`
	Enabled        types.Bool   `tfsdk:"enabled"`
	WebhookURL     types.String `tfsdk:"webhook_url"`
	WebhookToken   types.String `tfsdk:"webhook_token"`
	EmailAddress   types.String `tfsdk:"email_address"`

	DropConditionGroups []conditionGroupModel[dropConditionModel] `tfsdk:"drop_condition_groups"`
}

// dropConditionModel is a drop filter condition: the API accepts severity and
// field conditions only.
type dropConditionModel struct {
	Severity *severityConditionModel `tfsdk:"severity"`
	Field    *fieldConditionModel    `tfsdk:"field"`
}

var alertSourceProviders = []string{
	string(client.CreateAlertSourceRequestProviderAzuremonitor), string(client.CreateAlertSourceRequestProviderCloudamqp),
	string(client.CreateAlertSourceRequestProviderCloudwatch), string(client.CreateAlertSourceRequestProviderCoralogix),
	string(client.CreateAlertSourceRequestProviderCronitor), string(client.CreateAlertSourceRequestProviderDatadog),
	string(client.CreateAlertSourceRequestProviderEmail), string(client.CreateAlertSourceRequestProviderEmbraceio),
	string(client.CreateAlertSourceRequestProviderGrafana), string(client.CreateAlertSourceRequestProviderHttp),
	string(client.CreateAlertSourceRequestProviderJira), string(client.CreateAlertSourceRequestProviderNewrelic),
	string(client.CreateAlertSourceRequestProviderOpsgenie), string(client.CreateAlertSourceRequestProviderPagerduty),
	string(client.CreateAlertSourceRequestProviderPrometheus), string(client.CreateAlertSourceRequestProviderRunscope),
	string(client.CreateAlertSourceRequestProviderSentry), string(client.CreateAlertSourceRequestProviderSns),
}

func (r *AlertSourceResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_alert_source"
}

func (r *AlertSourceResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	computedSecret := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: description,
			Computed:            true,
			Sensitive:           true,
			PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
		}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "An alert source: the webhook URL, or inbound email address, a tool sends alerts to. Each alert that arrives is handed to the source's alert routing.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Numeric alert source ID.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Source name, unique among sources of the same `type` in the same scope: the same team, or organization level.",
				Required:            true,
				Validators:          []validator.String{utf16LengthAtMost(255), noSurroundingWhitespace},
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "The tool that sends to this source, such as `datadog`, `grafana`, `jira` (Jira Cloud), `pagerduty` (PagerDuty incidents), `http` or `email`. Changing it replaces the source, which gives it a new webhook URL.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(alertSourceProviders...)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"team_id": schema.StringAttribute{
				MarkdownDescription: "Numeric ID of the team the source belongs to. Omit for an organization-level source. Changing it replaces the source, which gives it a new webhook URL.",
				Optional:            true,
				Validators:          []validator.String{int32NumericID},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"alert_routing_id": schema.StringAttribute{
				MarkdownDescription: "Numeric ID of the alert routing that handles alerts arriving on this source. It must belong to the same team as the source, or be organization-level for an organization-level source.",
				Optional:            true,
				Validators:          []validator.String{int32NumericID},
			},
			"deduplication": schema.StringAttribute{
				MarkdownDescription: "Email sources only. Omit or set null for the provider default (`{{subject}}`); an empty string disables matching. Custom templates allow literal text and `{{subject}}`, `{{sender}}`, `{{body}}` variables. Templates and populated keys are limited to 500 characters. Matching stays within this source. Missing values become empty text; an empty result creates a separate alert. Removing a configured value restores the default. Identical first 500 characters or different templates that populate to the same text can match.",
				Optional:            true,
				Validators:          []validator.String{utf16LengthAtMost(500)},
			},
			"title_from": schema.StringAttribute{
				MarkdownDescription: "What titles the alerts created from this source. `summary`, on `prometheus` and `grafana` sources, titles an alert by its `summary` annotation when it has one, and the alert's description stops reading that annotation. An empty string uses the default title for the source's `type`. Omit or set null to leave the setting as it is, including a value chosen in the app; removing a configured value does not reset it, so set an empty string for that. Applies to alerts created afterwards; existing alerts keep their title. The API decides which values a `type` accepts and may add more.",
				Optional:            true,
				Computed:            true,
				Validators:          []validator.String{utf16LengthAtMost(64)},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether the source accepts alerts. A disabled source rejects what arrives on it. Defaults to `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"webhook_url":           computedSecret("URL the monitoring tool posts alerts to. Null for an `email` source."),
			"webhook_token":         computedSecret("Secret token at the end of `webhook_url`, for tools that take the token separately. Null for an `email` source."),
			"drop_condition_groups": dropConditionGroupsAttribute(),
			"email_address": schema.StringAttribute{
				MarkdownDescription: "Inbound address of an `email` source. Null for every other type.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *AlertSourceResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (r *AlertSourceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan AlertSourceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	var configuredTitleFrom types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("title_from"), &configuredTitleFrom)...)
	if resp.Diagnostics.HasError() {
		return
	}

	dropFilter, err := dropFilterRequest(plan.DropConditionGroups, false)
	if err != nil {
		resp.Diagnostics.AddError("Invalid drop_condition_groups", err.Error())
		return
	}
	res, err := r.client.CreateAlertSourceWithResponse(ctx, client.CreateAlertSourceJSONRequestBody{
		DropFilter:     dropFilter,
		Deduplication:  nullableString(plan.Deduplication),
		TitleFrom:      titleFromRequest(configuredTitleFrom),
		Name:           plan.Name.ValueString(),
		Provider:       client.CreateAlertSourceRequestProvider(plan.Type.ValueString()),
		TeamId:         nullableID[int](plan.TeamID),
		AlertRoutingId: nullableID[int](plan.AlertRoutingID),
		IsEnabled:      plan.Enabled.ValueBoolPointer(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Create alert source failed", err.Error())
		return
	}
	if res.JSON201 == nil {
		resp.Diagnostics.AddError("Create alert source failed", apiError(res.StatusCode(), res.Body))
		return
	}
	resp.Diagnostics.Append(setAlertSourceState(&plan, res.JSON201, false)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AlertSourceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state AlertSourceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := int32ID(state.ID, "id", &resp.Diagnostics)
	if !ok {
		return
	}

	res, err := r.client.GetAlertSourceWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Read alert source failed", err.Error())
		return
	}
	if res.StatusCode() == http.StatusNotFound {
		resp.State.RemoveResource(ctx)
		return
	}
	if res.JSON200 == nil {
		resp.Diagnostics.AddError("Read alert source failed", apiError(res.StatusCode(), res.Body))
		return
	}
	resp.Diagnostics.Append(setAlertSourceState(&state, res.JSON200, state.Name.IsNull())...)
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	}
}

func (r *AlertSourceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan AlertSourceResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	var configuredTitleFrom types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("title_from"), &configuredTitleFrom)...)
	var priorDropConditionGroups []conditionGroupModel[dropConditionModel]
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("drop_condition_groups"), &priorDropConditionGroups)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := int32ID(plan.ID, "id", &resp.Diagnostics)
	if !ok {
		return
	}
	dropFilter, err := dropFilterRequest(plan.DropConditionGroups, priorDropConditionGroups != nil)
	if err != nil {
		resp.Diagnostics.AddError("Invalid drop_condition_groups", err.Error())
		return
	}

	res, err := r.client.UpdateAlertSourceWithResponse(ctx, id, client.UpdateAlertSourceJSONRequestBody{
		DropFilter:     dropFilter,
		Deduplication:  nullableString(plan.Deduplication),
		TitleFrom:      titleFromRequest(configuredTitleFrom),
		Name:           plan.Name.ValueStringPointer(),
		AlertRoutingId: nullableID[int](plan.AlertRoutingID),
		IsEnabled:      plan.Enabled.ValueBoolPointer(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Update alert source failed", err.Error())
		return
	}
	if res.JSON200 == nil {
		resp.Diagnostics.AddError("Update alert source failed", apiError(res.StatusCode(), res.Body))
		return
	}
	resp.Diagnostics.Append(setAlertSourceState(&plan, res.JSON200, false)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *AlertSourceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state AlertSourceResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, ok := int32ID(state.ID, "id", &resp.Diagnostics)
	if !ok {
		return
	}

	res, err := r.client.DeleteAlertSourceWithResponse(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Delete alert source failed", err.Error())
		return
	}
	if res.StatusCode() != http.StatusNoContent && res.StatusCode() != http.StatusNotFound {
		resp.Diagnostics.AddError("Delete alert source failed", apiError(res.StatusCode(), res.Body))
	}
}

func (r *AlertSourceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if !isNumericID(req.ID) {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected a numeric alert source ID, got %q.", req.ID))
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// setAlertSourceState copies the source into the model. The drop filter is read
// only when the model manages it or the source is being imported, so a filter
// set in the app stays out of configurations that never mention it.
func setAlertSourceState(m *AlertSourceResourceModel, s *client.AlertSource, importing bool) diag.Diagnostics {
	var diags diag.Diagnostics
	m.ID = itoa(s.Id)
	m.Name = types.StringValue(s.Name)
	m.Type = types.StringValue(string(s.Provider))
	m.TeamID = idFromNullable(s.TeamId)
	m.AlertRoutingID = idFromNullable(s.AlertRoutingId)
	m.Enabled = types.BoolValue(s.IsEnabled)
	m.WebhookURL = stringFromNullable(s.WebhookUrl)
	m.WebhookToken = stringFromNullable(s.WebhookToken)
	m.EmailAddress = stringFromNullable(s.EmailAddress)
	m.Deduplication = stringFromNullable(s.Deduplication)
	// The API reports the default as null. Keep the configured empty string
	// that asked for it, so the state still matches the configuration.
	if titleFrom := stringFromNullable(s.TitleFrom); !titleFrom.IsNull() || !m.TitleFrom.Equal(types.StringValue(defaultTitleFrom)) {
		m.TitleFrom = titleFrom
	}
	if m.DropConditionGroups == nil && !importing {
		return diags
	}
	groups, err := dropConditionGroupsFromAPI(s.DropFilter)
	if err != nil {
		diags.AddError("Unsupported alert source drop filter", fmt.Sprintf("Alert source %d: %s.", s.Id, err))
		return diags
	}
	m.DropConditionGroups = groups
	return diags
}

func dropConditionGroupsAttribute() schema.ListNestedAttribute {
	kinds := conditionAttributes()
	for name := range kinds {
		if name != "severity" && name != "field" {
			delete(kinds, name)
		}
	}
	if value, ok := kinds["field"].Attributes["value"].(schema.StringAttribute); ok {
		value.Validators = []validator.String{stringvalidator.LengthAtLeast(1)}
		kinds["field"].Attributes["value"] = value
	}
	return conditionGroupsAttribute("Incoming events that match any group are dropped before they become alerts: they create no alert, page no one and do not count as a repeat of an open alert. "+
		"Acknowledgements, closes and resolves for alerts that already exist are never dropped. "+
		"Omit to leave the source's filter as it is, including one set in the app; removing the argument after Terraform has set it clears the filter. "+
		"Importing a source reads its filter, so copy the filter into the configuration after an import, or the next apply clears it. "+
		"Applies to events that arrive afterwards.", kinds)
}

type dropFilterJSON struct {
	LogicalOperator string            `json:"logicalOperator"`
	Conditions      []json.RawMessage `json:"conditions"`
}

// dropFilterRequest leaves the filter out when the configuration does not set
// it, so the API keeps the stored filter, unless Terraform set the filter
// before: then it clears it.
func dropFilterRequest(groups []conditionGroupModel[dropConditionModel], managed bool) (nullable.Nullable[client.AlertSourceDropFilter], error) {
	if groups == nil {
		if managed {
			return nullable.NewNullNullable[client.AlertSourceDropFilter](), nil
		}
		return nullable.Nullable[client.AlertSourceDropFilter]{}, nil
	}
	items, operator, err := conditionGroupsToJSON(groups)
	if err != nil {
		return nil, err
	}
	filter, err := decodeJSON[client.AlertSourceDropFilter](dropFilterJSON{LogicalOperator: operator, Conditions: items})
	if err != nil {
		return nil, err
	}
	return nullable.NewNullableWithValue(filter), nil
}

func dropConditionGroupsFromAPI(filter nullable.Nullable[client.AlertSourceDropFilter]) ([]conditionGroupModel[dropConditionModel], error) {
	if !filter.IsSpecified() || filter.IsNull() {
		return nil, nil
	}
	f, err := decodeJSON[dropFilterJSON](filter.MustGet())
	if err != nil {
		return nil, err
	}
	return conditionGroupsFromJSON(f.Conditions, f.LogicalOperator, dropConditionFromJSON)
}

func (c dropConditionModel) toJSON() (json.RawMessage, error) {
	return conditionModel{Severity: c.Severity, Field: c.Field}.toJSON()
}

func dropConditionFromJSON(raw []byte) (dropConditionModel, error) {
	c, err := conditionFromJSON(raw)
	if err != nil {
		return dropConditionModel{}, err
	}
	if c.Severity == nil && c.Field == nil {
		return dropConditionModel{}, fmt.Errorf("a drop filter takes severity and field conditions only")
	}
	return dropConditionModel{Severity: c.Severity, Field: c.Field}, nil
}

// defaultTitleFrom is what a configuration writes to ask for the default
// title. The API takes null for it and never accepts an empty string.
const defaultTitleFrom = ""

// titleFromRequest leaves the field out when the configuration does not set
// it, so the API keeps the stored setting.
func titleFromRequest(configured types.String) nullable.Nullable[client.AlertSourceTitleFrom] {
	switch {
	case configured.IsNull() || configured.IsUnknown():
		return nullable.Nullable[client.AlertSourceTitleFrom]{}
	case configured.ValueString() == defaultTitleFrom:
		return nullable.NewNullNullable[client.AlertSourceTitleFrom]()
	default:
		return nullable.NewNullableWithValue(configured.ValueString())
	}
}

func (r *AlertSourceResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	// Read only what the check needs: the rest of the configuration, such as a
	// drop filter from a variable, can still be unknown here.
	var deduplication, sourceType types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("deduplication"), &deduplication)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("type"), &sourceType)...)
	if resp.Diagnostics.HasError() || deduplication.IsNull() || deduplication.IsUnknown() {
		return
	}
	if !sourceType.IsUnknown() && sourceType.ValueString() != "email" {
		resp.Diagnostics.AddAttributeError(path.Root("deduplication"), "Unsupported deduplication", "Configurable deduplication is available for email sources only.")
		return
	}
}
