resource "vibeoncall_alert_source" "datadog" {
  name    = "Datadog production"
  type    = "datadog"
  team_id = vibeoncall_team.payments.id

  lifecycle {
    create_before_destroy = true
  }
}

# Hand the webhook URL to the monitoring tool's own provider.
resource "datadog_webhook" "vibeoncall" {
  name      = "vibeoncall-payments"
  url       = vibeoncall_alert_source.datadog.webhook_url
  encode_as = "json"
}

# Each email creates its own alert; normal alert routing still applies.
resource "vibeoncall_alert_source" "email" {
  name             = "Email alerts"
  type             = "email"
  team_id          = vibeoncall_team.payments.id
  alert_routing_id = vibeoncall_alert_route.payments.id
  deduplication    = ""
}

# Omit deduplication (or set null) to match by subject within this source.
# To include the sender, use deduplication = "{{subject}}-{{sender}}".
# Templates and populated matching keys are limited to 500 characters.

# Title each alert by its summary annotation, when it has one.
resource "vibeoncall_alert_source" "prometheus" {
  name       = "Prometheus production"
  type       = "prometheus"
  team_id    = vibeoncall_team.payments.id
  title_from = "summary"

  lifecycle {
    create_before_destroy = true
  }
}

# Removing title_from keeps the stored setting. To go back to the default
# title, set title_from = "".

# Drop low-severity events from staging, and any test event, before they
# become alerts. An event is dropped when it matches any group.
resource "vibeoncall_alert_source" "grafana" {
  name    = "Grafana production"
  type    = "grafana"
  team_id = vibeoncall_team.payments.id

  drop_condition_groups = [
    {
      operator = "AND"
      conditions = [
        { field = { field_path = "details.env", operator = "exact_match", value = "staging" } },
        { severity = { operator = "less_than_or_equal", severity = "SEV4" } },
      ]
    },
    {
      operator = "OR"
      conditions = [
        { field = { field_path = "title", operator = "contains", value = "[test]" } },
      ]
    },
  ]

  lifecycle {
    create_before_destroy = true
  }
}

# Without drop_condition_groups, Terraform leaves the source's filter as it is,
# including one set in the app. Removing it after Terraform set it clears it.
# After importing a source, copy its filter into the configuration, or the
# next apply clears it.
# A field that is missing from an event matches not_contains, so a filter on
# not_contains drops every event without that field.

# Configure this source's webhook_url in Jira Cloud's webhook settings.
resource "vibeoncall_alert_source" "jira" {
  name    = "Jira issues"
  type    = "jira"
  team_id = vibeoncall_team.payments.id

  lifecycle {
    create_before_destroy = true
  }
}

# Paste this source's webhook_url into a PagerDuty Generic Webhooks (v3) webhook.
# PagerDuty already pages the team, so the source has no alert route.
resource "vibeoncall_alert_source" "pagerduty" {
  name    = "PagerDuty incidents"
  type    = "pagerduty"
  team_id = vibeoncall_team.payments.id

  lifecycle {
    create_before_destroy = true
  }
}
