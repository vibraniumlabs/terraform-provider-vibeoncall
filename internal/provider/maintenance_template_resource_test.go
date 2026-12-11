package provider

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestMaintenanceTemplateLifecycle(t *testing.T) {
	api, srv := newFakeAPI(t)
	const template = "vibeoncall_maintenance_template.deploy"
	const window = "vibeoncall_maintenance_window.deploy"
	start := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	config := func(templateArgs, windowArgs, name string) string {
		return providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_team" "ops" { name = "Operations" }

resource "vibeoncall_maintenance_template" "deploy" {
  name = "Deployment"
  %s
}

resource "vibeoncall_maintenance_window" "deploy" {
  name     = %q
  start_at = %q
  end_at   = %q
  %s
}
`, templateArgs, name, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), windowArgs)
	}
	const fromTemplate = "template_id = vibeoncall_maintenance_template.deploy.id"
	scoped := config("team_id = vibeoncall_team.ops.id\ndescription = \"Deployment alerts\"\n"+datadogAtMostSev3, fromTemplate, "Deploy")
	cleared := config("", fromTemplate, "Renamed")
	const snapshot = `[
		{"type":"provider","rule":{"operator":"one_of","providers":["datadog","grafana"]}},
		{"type":"severity","rule":{"operator":"less_than_or_equal","severity":"SEV3"}}
	]`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{
				Config: scoped,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(template, "team_id", "1"),
					resource.TestCheckResourceAttr(template, "description", "Deployment alerts"),
					resource.TestCheckResourceAttr(template, "condition_groups.0.conditions.#", "2"),
					resource.TestCheckResourceAttr(window, "template_id", "1"),
					api.checkWindowConditions("AND", snapshot),
				),
			},
			{ResourceName: template, ImportState: true, ImportStateVerify: true},
			{
				ResourceName: window, ImportState: true,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					if len(states) != 1 {
						return fmt.Errorf("import returned %d windows", len(states))
					}
					a := states[0].Attributes
					if a["template_id"] != "" || a["team_id"] != "1" || a["condition_groups.0.conditions.#"] != "2" {
						return fmt.Errorf("unexpected imported scope: %v", a)
					}
					return nil
				},
			},
			{
				Config: cleared,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(template, "id", "1"),
					resource.TestCheckNoResourceAttr(template, "description"),
					resource.TestCheckNoResourceAttr(template, "team_id"),
					resource.TestCheckNoResourceAttr(template, "condition_groups.0.operator"),
					resource.TestCheckResourceAttr(window, "id", "1"),
					resource.TestCheckResourceAttr(window, "name", "Renamed"),
					api.checkWindowConditions("AND", snapshot),
					api.checkWindowPatchOmits("templateId", "teamId", "conditions", "conditionsLogicalOperator"),
				),
			},
			{Config: cleared, PlanOnly: true},
			{
				Config: config("", "", "Inline"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(window, "id", "2"),
					resource.TestCheckNoResourceAttr(window, "template_id"),
					api.checkWindowConditions("", ""),
				),
			},
			{
				PreConfig: func() {
					api.mu.Lock()
					defer api.mu.Unlock()
					delete(api.templates, 1)
				},
				Config: config(stagingTemplateConditions, fromTemplate, "Deploy"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(template, "id", "2"),
					resource.TestCheckResourceAttr(window, "template_id", "2"),
					resource.TestCheckResourceAttr(window, "id", "3"),
					resource.TestCheckResourceAttr(template, "condition_groups.#", "2"),
				),
			},
		},
	})
}

const stagingTemplateConditions = `
  condition_groups = [
    { operator = "AND", conditions = [{ provider = { providers = ["grafana"] } }] },
    { operator = "OR", conditions = [{ field = { field_path = "details.env", operator = "exact_match", value = "staging" } }] },
  ]
`

func TestMaintenanceWindowTemplateConflicts(t *testing.T) {
	_, srv := newFakeAPI(t)
	for name, args := range map[string]string{"team": `team_id = "1"`, "conditions": datadogAtMostSev3} {
		t.Run(name, func(t *testing.T) {
			cfg := providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_maintenance_window" "deploy" {
  name        = "Deploy"
  template_id = "1"
  start_at    = "2027-01-01T00:00:00Z"
  end_at      = "2027-01-02T00:00:00Z"
  %s
}
`, args)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps:                    []resource.TestStep{{Config: cfg, PlanOnly: true, ExpectError: regexp.MustCompile(`cannot be specified when "template_id"`)}},
			})
		})
	}
}

func TestMaintenanceWindowRejectsTemplateChangeAfterStart(t *testing.T) {
	api, srv := newFakeAPI(t)
	start := time.Now().Add(-time.Hour).UTC()
	config := func(templateID string) string {
		return providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_maintenance_template" "deploy" { name = "Deployment" }
resource "vibeoncall_maintenance_window" "deploy" {
  name        = "Deploy"
  template_id = %s
  start_at    = %q
  end_at      = %q
}
`, templateID, start.Format(time.RFC3339), start.Add(2*time.Hour).Format(time.RFC3339))
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config("vibeoncall_maintenance_template.deploy.id")},
			{Config: config("null"), PlanOnly: true, ExpectError: regexp.MustCompile("Cannot replace a started maintenance window")},
		},
	})
}
