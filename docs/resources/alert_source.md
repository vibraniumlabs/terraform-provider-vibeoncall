---
page_title: "vibeoncall_alert_source Resource - vibeoncall"
subcategory: ""
description: |-
  An alert source: the webhook URL, or inbound email address, a tool sends alerts to. Each alert that arrives is handed to the source's alert routing.
---

# vibeoncall_alert_source (Resource)

An alert source: the webhook URL, or inbound email address, a tool sends alerts to. Each alert that arrives is handed to the source's alert routing.

~> **Note** Every read returns the webhook token, so the API key needs the `alertSource.manage` permission even to plan or refresh this resource.

Changing `type` or `team_id` replaces the source, and the new source has a new `webhook_url`. Set `create_before_destroy`, as in the example, so the old URL keeps accepting alerts until the monitoring tool's configuration, referencing `webhook_url`, moves to the new one.

~> **Note** Removing `title_from` from the configuration does not reset it: Terraform then leaves the setting alone, including a value chosen in the app. Set `title_from = ""` to go back to the default title.

## Example Usage

For Jira Cloud, set `type = "jira"` and configure the source's `webhook_url` in Jira's webhook settings. No connected Jira account or Jira API credentials are required. You can match these alerts in alert routing rules and maintenance windows with `provider = { providers = ["jira"] }`.

For PagerDuty, set `type = "pagerduty"` and paste the source's `webhook_url` into a PagerDuty webhook: in PagerDuty, open **Integrations → Generic Webhooks (v3)**, choose **New Webhook**, set **Scope Type** to **Account** (or add it from one service's **Integrations** tab to send only that service), and subscribe to every incident event. No PagerDuty API key is required. Each PagerDuty incident becomes an alert that follows the incident's acknowledge and resolve. PagerDuty already pages your team, so the source needs no `alert_routing_id`. If you give it one, its rules see these alerts, so make sure none of them escalates: an `escalate` rule pages its targets a second time, while `do_nothing` pages no one. A routing shared with other sources can tell these alerts apart with `provider = { providers = ["pagerduty"] }`, for example to `do_nothing` for them, and maintenance windows match them the same way.

```terraform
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
```

<!-- schema generated by tfplugindocs -->
## Schema

### Required

- `name` (String) Source name, unique among sources of the same `type` in the same scope: the same team, or organization level.
- `type` (String) The tool that sends to this source, such as `datadog`, `grafana`, `jira` (Jira Cloud), `pagerduty` (PagerDuty incidents), `http` or `email`. Changing it replaces the source, which gives it a new webhook URL.

### Optional

- `alert_routing_id` (String) Numeric ID of the alert routing that handles alerts arriving on this source. It must belong to the same team as the source, or be organization-level for an organization-level source.
- `deduplication` (String) Email sources only. Omit or set null for the provider default (`{{subject}}`); an empty string disables matching. Custom templates allow literal text and `{{subject}}`, `{{sender}}`, `{{body}}` variables. Templates and populated keys are limited to 500 characters. Matching stays within this source. Missing values become empty text; an empty result creates a separate alert. Removing a configured value restores the default. Identical first 500 characters or different templates that populate to the same text can match.
- `drop_condition_groups` (Attributes List) Incoming events that match any group are dropped before they become alerts: they create no alert, page no one and do not count as a repeat of an open alert. Acknowledgements, closes and resolves for alerts that already exist are never dropped. Omit to leave the source's filter as it is, including one set in the app; removing the argument after Terraform has set it clears the filter. Importing a source reads its filter, so copy the filter into the configuration after an import, or the next apply clears it. Applies to events that arrive afterwards. (see [below for nested schema](#nestedatt--drop_condition_groups))
- `enabled` (Boolean) Whether the source accepts alerts. A disabled source rejects what arrives on it. Defaults to `true`.
- `team_id` (String) Numeric ID of the team the source belongs to. Omit for an organization-level source. Changing it replaces the source, which gives it a new webhook URL.
- `title_from` (String) What titles the alerts created from this source. `summary`, on `prometheus` and `grafana` sources, titles an alert by its `summary` annotation when it has one, and the alert's description stops reading that annotation. An empty string uses the default title for the source's `type`. Omit or set null to leave the setting as it is, including a value chosen in the app; removing a configured value does not reset it, so set an empty string for that. Applies to alerts created afterwards; existing alerts keep their title. The API decides which values a `type` accepts and may add more.

### Read-Only

- `email_address` (String) Inbound address of an `email` source. Null for every other type.
- `id` (String) Numeric alert source ID.
- `webhook_token` (String, Sensitive) Secret token at the end of `webhook_url`, for tools that take the token separately. Null for an `email` source.
- `webhook_url` (String, Sensitive) URL the monitoring tool posts alerts to. Null for an `email` source.

<a id="nestedatt--drop_condition_groups"></a>
### Nested Schema for `drop_condition_groups`

Required:

- `conditions` (Attributes List) Conditions in the group. Each sets exactly one of `field` or `severity`. (see [below for nested schema](#nestedatt--drop_condition_groups--conditions))
- `operator` (String) `AND` to require every condition in the group, `OR` to require any.

<a id="nestedatt--drop_condition_groups--conditions"></a>
### Nested Schema for `drop_condition_groups.conditions`

Optional:

- `field` (Attributes) Matches a field of the incoming alert payload. (see [below for nested schema](#nestedatt--drop_condition_groups--conditions--field))
- `severity` (Attributes) Matches the alert severity. `SEV0` is the most severe and `SIGNAL` the least. (see [below for nested schema](#nestedatt--drop_condition_groups--conditions--severity))

<a id="nestedatt--drop_condition_groups--conditions--field"></a>
### Nested Schema for `drop_condition_groups.conditions.field`

Required:

- `field_path` (String) Dot-path into the incoming payload. The alert source's own fields are under `details`, for example `details.env`. A path that matches nothing never matches, except with `not_contains`, which matches it: `not_contains` matches whenever `contains` does not.
- `operator` (String) One of `contains`, `exact_match`, `not_contains`, `matches_regex`.
- `value` (String) Value to compare against, or the regular expression for `matches_regex`.

Optional:

- `case_sensitive` (Boolean) Whether the comparison is case-sensitive.


<a id="nestedatt--drop_condition_groups--conditions--severity"></a>
### Nested Schema for `drop_condition_groups.conditions.severity`

Required:

- `operator` (String) One of `equal_to`, `less_than`, `greater_than`, `less_than_or_equal`, `greater_than_or_equal`. `greater_than` means more severe, so `less_than_or_equal` with `SEV3` matches SEV3, SEV4, SEV5 and SIGNAL.
- `severity` (String) One of `SEV0` to `SEV5`, or `SIGNAL`.

## Import

Import is supported using the following syntax:

The [`terraform import` command](https://developer.hashicorp.com/terraform/cli/commands/import) can be used, for example:

```shell
# Import by numeric alert source ID.
terraform import vibeoncall_alert_source.datadog 42
```
