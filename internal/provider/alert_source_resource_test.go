package provider

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func alertSourceConfig(baseURL, source string) string {
	return providerConfig(baseURL) + fmt.Sprintf(`
resource "vibeoncall_team" "payments" {
  name = "Payments"
}

resource "vibeoncall_alert_source" "datadog" {
  team_id = vibeoncall_team.payments.id
  %s
}
`, source)
}

func seedTeamRoutings(api *fakeAPI) {
	teamID := 1
	api.seedRouting(10, &teamID)
	api.seedRouting(11, &teamID)
	api.seedRouting(20, nil)
}

func TestAlertSourceResourceLifecycle(t *testing.T) {
	api, srv := newFakeAPI(t)
	seedTeamRoutings(api)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{
				Config: alertSourceConfig(srv.URL, `
  name             = "Datadog production"
  type             = "datadog"
  alert_routing_id = "10"
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "id", "1"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "team_id", "1"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "alert_routing_id", "10"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "enabled", "true"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "webhook_url", "https://api.example.com/webhooks/datadog/token-1"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "webhook_token", "token-1"),
					resource.TestCheckNoResourceAttr("vibeoncall_alert_source.datadog", "email_address"),
				),
			},
			{
				Config: alertSourceConfig(srv.URL, `
  name             = "Datadog prod"
  type             = "datadog"
  alert_routing_id = "11"
  enabled          = false
`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("vibeoncall_alert_source.datadog", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "id", "1"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "name", "Datadog prod"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "alert_routing_id", "11"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "enabled", "false"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "webhook_token", "token-1"),
				),
			},
			{
				ResourceName:      "vibeoncall_alert_source.datadog",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: alertSourceConfig(srv.URL, `
  name = "Datadog prod"
  type = "datadog"
`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("vibeoncall_alert_source.datadog", "alert_routing_id"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "enabled", "true"),
				),
			},
			{
				PreConfig:          func() { api.removeSource(1) },
				Config:             alertSourceConfig(srv.URL, `name = "Datadog prod"`+"\n"+`type = "datadog"`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAlertSourceResourceTypeChangeReplaces(t *testing.T) {
	api, srv := newFakeAPI(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: alertSourceConfig(srv.URL, `name = "Alerts"`+"\n"+`type = "datadog"`)},
			{
				Config: alertSourceConfig(srv.URL, `name = "Alerts"`+"\n"+`type = "email"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("vibeoncall_alert_source.datadog", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "id", "2"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "email_address", "source-2@alerts.example.com"),
					resource.TestCheckNoResourceAttr("vibeoncall_alert_source.datadog", "webhook_url"),
					resource.TestCheckNoResourceAttr("vibeoncall_alert_source.datadog", "webhook_token"),
				),
			},
		},
	})
}

func TestAlertSourceResourceJira(t *testing.T) {
	api, srv := newFakeAPI(t)
	seedTeamRoutings(api)
	const source = "vibeoncall_alert_source.jira"
	config := func(name, routing string, enabled bool) string {
		return providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_team" "payments" {
  name = "Payments"
}
resource "vibeoncall_alert_source" "jira" {
  name             = %q
  type             = "jira"
  team_id          = vibeoncall_team.payments.id
  alert_routing_id = %q
  enabled          = %t
}
`, name, routing, enabled)
	}
	updated := config("Jira issues renamed", "11", false)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{
				Config: config("Jira issues", "10", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(source, "type", "jira"),
					resource.TestCheckResourceAttr(source, "alert_routing_id", "10"),
					resource.TestCheckResourceAttr(source, "webhook_url", "https://api.example.com/webhooks/jira/token-1"),
					resource.TestCheckResourceAttr(source, "webhook_token", "token-1"),
					resource.TestCheckNoResourceAttr(source, "email_address"),
				),
			},
			{
				Config: updated,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(source, plancheck.ResourceActionUpdate)},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(source, "id", "1"),
					resource.TestCheckResourceAttr(source, "type", "jira"),
					resource.TestCheckResourceAttr(source, "name", "Jira issues renamed"),
					resource.TestCheckResourceAttr(source, "alert_routing_id", "11"),
					resource.TestCheckResourceAttr(source, "enabled", "false"),
					resource.TestCheckResourceAttr(source, "webhook_url", "https://api.example.com/webhooks/jira/token-1"),
					resource.TestCheckResourceAttr(source, "webhook_token", "token-1"),
				),
			},
			{ResourceName: source, ImportState: true, ImportStateVerify: true},
			{Config: updated, PlanOnly: true},
		},
	})
}

func TestAlertSourceResourcePagerDuty(t *testing.T) {
	api, srv := newFakeAPI(t)
	const source = "vibeoncall_alert_source.pagerduty"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{{
			Config: providerConfig(srv.URL) + `
resource "vibeoncall_team" "payments" {
  name = "Payments"
}
resource "vibeoncall_alert_source" "pagerduty" {
  name    = "PagerDuty incidents"
  type    = "pagerduty"
  team_id = vibeoncall_team.payments.id
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(source, "type", "pagerduty"),
				resource.TestCheckResourceAttr(source, "webhook_url", "https://api.example.com/webhooks/pagerduty/token-1"),
				resource.TestCheckNoResourceAttr(source, "alert_routing_id"),
				resource.TestCheckNoResourceAttr(source, "email_address"),
			),
		}},
	})
}

func TestAlertSourceResourceCronitor(t *testing.T) {
	api, srv := newFakeAPI(t)
	seedTeamRoutings(api)
	const source = "vibeoncall_alert_source.cronitor"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{{
			Config: providerConfig(srv.URL) + `
resource "vibeoncall_team" "payments" {
  name = "Payments"
}
resource "vibeoncall_alert_source" "cronitor" {
  name             = "Cron jobs"
  type             = "cronitor"
  team_id          = vibeoncall_team.payments.id
  alert_routing_id = "10"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(source, "type", "cronitor"),
				resource.TestCheckResourceAttr(source, "webhook_url", "https://api.example.com/webhooks/cronitor/token-1"),
				resource.TestCheckNoResourceAttr(source, "email_address"),
			),
		}},
	})
}

func TestAlertSourceResourceRunscope(t *testing.T) {
	api, srv := newFakeAPI(t)
	seedTeamRoutings(api)
	const source = "vibeoncall_alert_source.runscope"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{{
			Config: providerConfig(srv.URL) + `
resource "vibeoncall_team" "payments" {
  name = "Payments"
}
resource "vibeoncall_alert_source" "runscope" {
  name             = "API tests"
  type             = "runscope"
  team_id          = vibeoncall_team.payments.id
  alert_routing_id = "10"
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(source, "type", "runscope"),
				resource.TestCheckResourceAttr(source, "webhook_url", "https://api.example.com/webhooks/runscope/token-1"),
				resource.TestCheckNoResourceAttr(source, "email_address"),
			),
		}},
	})
}

func TestAlertSourceResourceDisabledInAppIsReEnabled(t *testing.T) {
	api, srv := newFakeAPI(t)
	config := alertSourceConfig(srv.URL, `name = "Alerts"`+"\n"+`type = "grafana"`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() { api.setSourceEnabled(1, false) },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("vibeoncall_alert_source.datadog", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("vibeoncall_alert_source.datadog", "enabled", "true"),
			},
		},
	})
}

func TestAlertSourceResourceOrganizationLevel(t *testing.T) {
	api, srv := newFakeAPI(t)
	seedTeamRoutings(api)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{
				Config: providerConfig(srv.URL) + `
resource "vibeoncall_alert_source" "shared" {
  name             = "Shared"
  type             = "http"
  alert_routing_id = "20"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("vibeoncall_alert_source.shared", "team_id"),
					resource.TestCheckResourceAttr("vibeoncall_alert_source.shared", "alert_routing_id", "20"),
				),
			},
		},
	})
}

func TestAlertSourceResourceRejectsRoutingOutsideItsTeam(t *testing.T) {
	api, srv := newFakeAPI(t)
	seedTeamRoutings(api)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{{
			Config:      alertSourceConfig(srv.URL, `name = "Alerts"`+"\n"+`type = "datadog"`+"\n"+`alert_routing_id = "20"`),
			ExpectError: regexp.MustCompile(`outside the source scope`),
		}},
	})
}

func TestAlertSourceResourceRejectsMalformedImportID(t *testing.T) {
	_, srv := newFakeAPI(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		Steps: []resource.TestStep{{
			Config:        providerConfig(srv.URL) + `resource "vibeoncall_alert_source" "x" { ` + "\n" + `name = "X"` + "\n" + `type = "datadog"` + "\n}",
			ResourceName:  "vibeoncall_alert_source.x",
			ImportState:   true,
			ImportStateId: "Datadog",
			ExpectError:   regexp.MustCompile(`Invalid import ID`),
		}},
	})
}

func TestAlertSourceResourceValidation(t *testing.T) {
	_, srv := newFakeAPI(t)

	for name, tc := range map[string]struct {
		attrs string
		want  string
	}{
		"unknown type":              {`name = "X"` + "\n" + `type = "zabbix"`, `value must be one of`},
		"heartbeat is not a source": {`name = "X"` + "\n" + `type = "heartbeat"`, `value must be one of`},
		"padded name":               {`name = " X"` + "\n" + `type = "datadog"`, `must not be empty or start or end with whitespace`},
		"routing beyond int32":      {`name = "X"` + "\n" + `type = "datadog"` + "\n" + `alert_routing_id = "2147483648"`, `at most 2147483647`},
	} {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      providerConfig(srv.URL) + "resource \"vibeoncall_alert_source\" \"x\" {\n" + tc.attrs + "\n}",
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.want),
				}},
			})
		})
	}
}

func TestAlertSourceResourceEmailDeduplication(t *testing.T) {
	api, srv := newFakeAPI(t)
	config := func(setting string) string {
		return providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_alert_source" "email" {
  name = "Email alerts"
  type = "email"
  %s
}
`, setting)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config(""), Check: resource.TestCheckNoResourceAttr("vibeoncall_alert_source.email", "deduplication")},
			{Config: config(`deduplication = ""`), Check: resource.TestCheckResourceAttr("vibeoncall_alert_source.email", "deduplication", "")},
			{ResourceName: "vibeoncall_alert_source.email", ImportState: true, ImportStateVerify: true},
			{Config: config(`deduplication = "{{subject}}-{{sender}}"`), Check: resource.TestCheckResourceAttr("vibeoncall_alert_source.email", "deduplication", "{{subject}}-{{sender}}")},
			{ResourceName: "vibeoncall_alert_source.email", ImportState: true, ImportStateVerify: true},
			{Config: config(""), Check: resource.TestCheckNoResourceAttr("vibeoncall_alert_source.email", "deduplication")},
			{Config: config(""), PlanOnly: true, ExpectNonEmptyPlan: false},
			{Config: config(`deduplication = "literal"`), Check: resource.TestCheckResourceAttr("vibeoncall_alert_source.email", "deduplication", "literal")},
			{Config: config(`deduplication = null`), Check: resource.TestCheckNoResourceAttr("vibeoncall_alert_source.email", "deduplication")},
			{ResourceName: "vibeoncall_alert_source.email", ImportState: true, ImportStateVerify: true},
		},
	})
}

func TestAlertSourceResourceDefaultDeduplicationImport(t *testing.T) {
	api, srv := newFakeAPI(t)
	api.sources[77] = &fakeSource{ID: 77, Name: "Existing email", Provider: "email", IsEnabled: true}
	config := func(name string) string {
		return providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_alert_source" "email" {
  name = %q
  type = "email"
}
`, name)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config("Existing email"), ResourceName: "vibeoncall_alert_source.email", ImportState: true, ImportStateId: "77", ImportStatePersist: true},
			{Config: config("Existing email"), PlanOnly: true, ExpectNonEmptyPlan: false},
			{Config: config("Renamed email"), Check: resource.TestCheckNoResourceAttr("vibeoncall_alert_source.email", "deduplication")},
		},
	})
}

func TestAlertSourceResourceRejectsInvalidDeduplication(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, tc := range []struct{ provider, setting, error string }{
		{"datadog", `deduplication = ""`, "email sources only"},
		{"email", `deduplication = "` + strings.Repeat("a", 501) + `"`, "500"},
		{"email", `deduplication = "` + strings.Repeat("😀", 251) + `"`, "500"},
	} {
		t.Run(tc.provider+tc.setting, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: providerConfig(srv.URL) + fmt.Sprintf(`
resource "vibeoncall_alert_source" "source" {
  name = "Alert source"
  type = %q
  %s
}
`, tc.provider, tc.setting),
					ExpectError: regexp.MustCompile(tc.error),
				}},
			})
		})
	}
}

func titleFromConfig(baseURL, name, sourceType, setting string) string {
	return providerConfig(baseURL) + fmt.Sprintf(`
resource "vibeoncall_alert_source" "source" {
  name = %q
  type = %q
  %s
}
`, name, sourceType, setting)
}

func TestAlertSourceResourceTitleFrom(t *testing.T) {
	api, srv := newFakeAPI(t)
	const address = "vibeoncall_alert_source.source"
	config := func(name, setting string) string { return titleFromConfig(srv.URL, name, "prometheus", setting) }
	summary := strPtr("summary")
	noChanges := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config("Prometheus", ""), Check: resource.TestCheckNoResourceAttr(address, "title_from")},
			{Config: config("Prometheus", `title_from = "summary"`), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "title_from", "summary"),
				api.checkSourceTitleFrom(summary, true),
			)},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
			// Removing the attribute, or setting it to null, keeps the stored value.
			{Config: config("Prometheus", ""), ConfigPlanChecks: noChanges},
			{Config: config("Prometheus", `title_from = null`), ConfigPlanChecks: noChanges},
			{Config: config("Prometheus alerts", ""), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "title_from", "summary"),
				api.checkSourceTitleFrom(summary, false),
			)},
			// An empty string asks for the default, which the API stores as null.
			{Config: config("Prometheus alerts", `title_from = ""`), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "title_from", ""),
				api.checkSourceTitleFrom(nil, true),
			)},
			{Config: config("Prometheus alerts", `title_from = ""`), ConfigPlanChecks: noChanges},
			// A configured value is restored after the app changes it.
			{
				PreConfig: func() { api.setSourceTitleFrom(1, summary) },
				Config:    config("Prometheus alerts", `title_from = ""`),
				Check:     api.checkSourceTitleFrom(nil, true),
			},
			{Config: config("Prometheus alerts", `title_from = "summary"`), Check: api.checkSourceTitleFrom(summary, true)},
			{
				PreConfig: func() { api.setSourceTitleFrom(1, nil) },
				Config:    config("Prometheus alerts", `title_from = "summary"`),
				Check:     api.checkSourceTitleFrom(summary, true),
			},
		},
	})
}

func TestAlertSourceResourceTitleFromOnCreate(t *testing.T) {
	api, srv := newFakeAPI(t)
	const address = "vibeoncall_alert_source.source"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: titleFromConfig(srv.URL, "Grafana", "grafana", `title_from = "summary"`), Check: resource.TestCheckResourceAttr(address, "title_from", "summary")},
			// Replacing the source starts from the new type's default.
			{Config: titleFromConfig(srv.URL, "Grafana", "datadog", ""), Check: resource.TestCheckNoResourceAttr(address, "title_from")},
			{Config: titleFromConfig(srv.URL, "Grafana", "sentry", `title_from = ""`), Check: resource.TestCheckResourceAttr(address, "title_from", "")},
		},
	})
}

func TestAlertSourceResourceKeepsTitleFromSetInApp(t *testing.T) {
	api, srv := newFakeAPI(t)
	const address = "vibeoncall_alert_source.source"
	summary := strPtr("summary")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: titleFromConfig(srv.URL, "Prometheus", "prometheus", "")},
			{
				PreConfig:        func() { api.setSourceTitleFrom(1, summary) },
				Config:           titleFromConfig(srv.URL, "Prometheus", "prometheus", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				Check:            resource.TestCheckResourceAttr(address, "title_from", "summary"),
			},
			{
				Config: titleFromConfig(srv.URL, "Prometheus alerts", "prometheus", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(address, "title_from", "summary"),
					api.checkSourceTitleFrom(summary, false),
				),
			},
		},
	})
}

func TestAlertSourceResourceRejectsInvalidTitleFrom(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, tc := range []struct{ name, sourceType, setting, error string }{
		{"too long", "prometheus", `title_from = "` + strings.Repeat("a", 65) + `"`, "64"},
		// The provider does not list the values: the API decides, and says so.
		{"unsupported type", "datadog", `title_from = "summary"`, `not available for datadog\s+sources`},
		{"unknown value", "grafana", `title_from = "labels"`, `not available for grafana\s+sources`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      titleFromConfig(srv.URL, "Alert source", tc.sourceType, tc.setting),
					ExpectError: regexp.MustCompile(tc.error),
				}},
			})
		})
	}
}

const (
	dropDebugEvents = `
  drop_condition_groups = [{
    operator = "AND"
    conditions = [
      { severity = { operator = "less_than_or_equal", severity = "SEV4" } },
      { field = { field_path = "details.env", operator = "exact_match", value = "staging", case_sensitive = true } },
    ]
  }]
`
	dropDebugEventsJSON = `{"logicalOperator":"AND","conditions":[
  {"type":"severity","rule":{"operator":"less_than_or_equal","severity":"SEV4"}},
  {"type":"field","rule":{"fieldPath":"details.env","operator":"exact_match","conditionValue":"staging","isCaseSensitive":true}}]}`

	dropTwoGroups = `
  drop_condition_groups = [
    {
      operator   = "AND"
      conditions = [{ field = { field_path = "details.env", operator = "exact_match", value = "staging" } }]
    },
    {
      operator = "OR"
      conditions = [
        { field = { field_path = "title", operator = "contains", value = "test" } },
        { severity = { operator = "equal_to", severity = "SIGNAL" } },
      ]
    },
  ]
`
	dropTwoGroupsJSON = `{"logicalOperator":"OR","conditions":[
  {"type":"group","operator":"AND","conditions":[
    {"type":"field","rule":{"fieldPath":"details.env","operator":"exact_match","conditionValue":"staging"}}]},
  {"type":"group","operator":"OR","conditions":[
    {"type":"field","rule":{"fieldPath":"title","operator":"contains","conditionValue":"test"}},
    {"type":"severity","rule":{"operator":"equal_to","severity":"SIGNAL"}}]}]}`

	dropSetInAppJSON = `{"logicalOperator":"AND","conditions":[{"type":"severity","rule":{"operator":"equal_to","severity":"SEV5"}}]}`
)

func TestAlertSourceResourceDropConditionGroups(t *testing.T) {
	api, srv := newFakeAPI(t)
	const address = "vibeoncall_alert_source.source"
	config := func(name, setting string) string { return titleFromConfig(srv.URL, name, "datadog", setting) }
	noChanges := resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config("Datadog", dropDebugEvents), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "drop_condition_groups.#", "1"),
				resource.TestCheckResourceAttr(address, "drop_condition_groups.0.conditions.0.severity.severity", "SEV4"),
				resource.TestCheckResourceAttr(address, "drop_condition_groups.0.conditions.1.field.case_sensitive", "true"),
				api.checkSourceDropFilter(dropDebugEventsJSON, false),
			)},
			{Config: config("Datadog", dropDebugEvents), ConfigPlanChecks: noChanges},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
			{Config: config("Datadog", dropTwoGroups), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(address, "drop_condition_groups.#", "2"),
				resource.TestCheckResourceAttr(address, "drop_condition_groups.1.operator", "OR"),
				api.checkSourceDropFilter(dropTwoGroupsJSON, true),
			)},
			{Config: config("Datadog", dropTwoGroups), ConfigPlanChecks: noChanges},
			{ResourceName: address, ImportState: true, ImportStateVerify: true},
			// A configured filter is restored after the app changes it.
			{
				PreConfig: func() { api.setSourceDropFilter(1, dropSetInAppJSON) },
				Config:    config("Datadog", dropTwoGroups),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(address, plancheck.ResourceActionUpdate),
				}},
				Check: api.checkSourceDropFilter(dropTwoGroupsJSON, true),
			},
			// Removing the argument clears the filter Terraform set.
			{Config: config("Datadog", ""), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(address, "drop_condition_groups.#"),
				api.checkSourceDropFilter("", true),
			)},
			// A filter set in the app is left alone while the configuration does not mention it.
			{
				PreConfig:        func() { api.setSourceDropFilter(1, dropSetInAppJSON) },
				Config:           config("Datadog", ""),
				ConfigPlanChecks: noChanges,
			},
			{Config: config("Datadog alerts", ""), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckNoResourceAttr(address, "drop_condition_groups.#"),
				api.checkSourceDropFilter(dropSetInAppJSON, false),
			)},
		},
	})
}

func TestAlertSourceResourceDropFilterClearedInApp(t *testing.T) {
	api, srv := newFakeAPI(t)
	config := titleFromConfig(srv.URL, "Datadog", "datadog", dropDebugEvents)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() { api.setSourceDropFilter(1, "") },
				Config:    config,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("vibeoncall_alert_source.source", plancheck.ResourceActionUpdate),
				}},
				Check: api.checkSourceDropFilter(dropDebugEventsJSON, true),
			},
		},
	})
}

func TestAlertSourceResourceRejectsInvalidDropConditionGroups(t *testing.T) {
	_, srv := newFakeAPI(t)
	for _, tc := range []struct{ name, setting, error string }{
		{"no groups", `drop_condition_groups = []`, "at least 1"},
		{"no conditions", `drop_condition_groups = [{ operator = "AND", conditions = [] }]`, "at least 1"},
		{"empty value", `drop_condition_groups = [{ operator = "AND", conditions = [{ field = { field_path = "title", operator = "contains", value = "" } }] }]`, "at least 1"},
		{"provider condition", `drop_condition_groups = [{ operator = "AND", conditions = [{ provider = { providers = ["datadog"] } }] }]`, `No attribute specified when one \(and only one\) of`},
		{"two kinds", `drop_condition_groups = [{ operator = "AND", conditions = [{
  severity = { operator = "equal_to", severity = "SEV1" }
  field    = { field_path = "title", operator = "contains", value = "x" }
}] }]`, `2 attributes specified when one \(and only one\) of`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      titleFromConfig(srv.URL, "Datadog", "datadog", tc.setting),
					ExpectError: regexp.MustCompile(tc.error),
				}},
			})
		})
	}
}

// The filter can come from a variable, or depend on another resource, both of
// which are unknown while Terraform validates the configuration.
func TestAlertSourceResourceDropConditionGroupsFromVariable(t *testing.T) {
	api, srv := newFakeAPI(t)
	config := providerConfig(srv.URL) + `
variable "drop_condition_groups" {
  type = list(object({
    operator = string
    conditions = list(object({
      severity = optional(object({ operator = string, severity = string }))
      field    = optional(object({ field_path = string, operator = string, value = string, case_sensitive = optional(bool) }))
    }))
  }))
  default = [{
    operator = "AND"
    conditions = [
      { severity = { operator = "less_than_or_equal", severity = "SEV4" } },
      { field = { field_path = "details.env", operator = "exact_match", value = "staging", case_sensitive = true } },
    ]
  }]
}

resource "vibeoncall_team" "payments" {
  name = "Payments"
}

resource "vibeoncall_alert_source" "source" {
  name                  = "Datadog"
  type                  = "datadog"
  drop_condition_groups = var.drop_condition_groups
}

resource "vibeoncall_alert_source" "team" {
  name = "Datadog team"
  type = "datadog"
  drop_condition_groups = [{
    operator   = "AND"
    conditions = [{ field = { field_path = "details.team", operator = "exact_match", value = vibeoncall_team.payments.id } }]
  }]
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories(),
		CheckDestroy:             api.checkNothingLeft,
		Steps: []resource.TestStep{
			{Config: config, Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("vibeoncall_alert_source.source", "drop_condition_groups.0.conditions.1.field.value", "staging"),
				resource.TestCheckResourceAttr("vibeoncall_alert_source.team", "drop_condition_groups.0.conditions.0.field.value", "1"),
			)},
			{Config: config, ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}}},
		},
	})
}
