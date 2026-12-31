## 0.1.7 (December 31, 2026)

ENHANCEMENTS:

* resource/vibeoncall_alert_source: Accept `type = "runscope"` for Runscope (BlazeMeter API Monitoring) webhook sources. Upgrade the provider to this version or later to configure Runscope sources.
* resource/vibeoncall_alert_source: Add `drop_condition_groups` to drop incoming events before they become alerts. A dropped event creates no alert, pages no one and doesn't count as a repeat of an open alert. Groups take severity and field conditions, as in alert routing. Acknowledgements, closes and resolves for existing alerts are never dropped. Without the attribute, Terraform leaves the source's filter as it is, including one set in the app; removing it after Terraform set it clears the filter. Importing a source reads its filter: copy it into the configuration after an import, or the next apply clears it.
* resource/vibeoncall_alert_route, resource/vibeoncall_maintenance_window, resource/vibeoncall_maintenance_template: The docs for `field_path` now say that a missing field matches `not_contains`.
* resource/vibeoncall_alert_route, resource/vibeoncall_maintenance_window: Accept `runscope` in provider conditions.
* resource/vibeoncall_alert_route: Accept `close_after_seconds` on a rule that pages (`escalate`), not only on a `do_nothing` rule. The alert closes once nothing new has happened on it for that long, **even if nobody has acknowledged it**. If the problem comes back after the close, it opens a new alert and pages again. With `delay_seconds`, `close_after_seconds` must be at least 300 seconds longer.

NOTES:

* Sync the bundled OpenAPI specification with the production API.
* Upgrading from 0.1.5 or earlier also brings the 0.1.6 change: `close_after_seconds` on a `do_nothing` rule of `vibeoncall_alert_route`. See the 0.1.6 entry in `CHANGELOG.md`.
* resource/vibeoncall_alert_route: The wait of `close_after_seconds` now also starts again when someone acknowledges the alert, reopens it or pages someone, not only on a new occurrence. Existing `do_nothing` rules close at the same time as before, or later.
* resource/vibeoncall_alert_route: Provider versions before 0.1.7 don't know the close delay of a rule that pages. They read the rule without it, with no warning, and the next apply that updates that routing removes the delay. Upgrade every configuration that manages a routing before you give one of its paging rules a close delay, in Terraform or in the app.

## 0.1.6 (December 24, 2026)

ENHANCEMENTS:

* resource/vibeoncall_alert_route: Add `close_after_seconds` to a `do_nothing` rule. The rule still pages no one, and also closes a matching alert once it has had no new occurrence for that many seconds (60 to 2592000, 30 days), if the alert is still open or acknowledged then. Each new occurrence starts the wait again.

NOTES:

* Sync the bundled OpenAPI specification with the production API.
* resource/vibeoncall_alert_route: Provider versions before 0.1.6 don't know the close delay. They read a rule with one as a plain `do_nothing` rule, with no warning, and the next apply that updates that routing (any change to it) sends the rule back without the delay, so it silently stops closing alerts. Upgrade every configuration that manages a routing before you give one of its rules a close delay, in Terraform or in the app.

## 0.1.5 (December 16, 2026)

ENHANCEMENTS:

* resource/vibeoncall_alert_source: Add `title_from` to choose what titles the alerts a source creates. `title_from = "summary"` titles Prometheus and Grafana alerts by their `summary` annotation, and an empty string restores the default title. Without the attribute, Terraform leaves the setting as it is, including a value chosen in the app.
* resource/vibeoncall_schedule: Add `handoff_interval` to rotations to hand off every 1 to 365 local calendar days. Without the attribute, a newly created rotation hands off daily or weekly, and an existing rotation keeps its current interval.

NOTES:

* Sync the bundled OpenAPI specification with the production API.
* resource/vibeoncall_escalation_policy: The API now lets a tier page every member of a team. This version does not manage those targets yet: applying a change to a policy removes team targets that were added to its tiers in the app.

## 0.1.4 (December 12, 2026)

FEATURES:

* **New Resource:** `vibeoncall_maintenance_template` saves a team scope and alert conditions to reuse in maintenance windows.

ENHANCEMENTS:

* resource/vibeoncall_maintenance_window: Add `template_id` to create a window from a maintenance template. The window copies the template's team and conditions when it is created; later template edits apply only to new windows. While `template_id` is set, Terraform keeps edits made to the window's conditions in the app. Changing or removing `template_id` replaces the window, which requires a future start time.
* resource/vibeoncall_alert_source: Accept `type = "cronitor"` for Cronitor webhook sources. Upgrade the provider to this version or later to configure Cronitor sources.
* resource/vibeoncall_alert_route, resource/vibeoncall_maintenance_window: Accept `cronitor` in provider conditions.

NOTES:

* Sync the bundled OpenAPI specification with the production API.

## 0.1.3 (December 1, 2026)

ENHANCEMENTS:

* resource/vibeoncall_alert_source: Accept `type = "pagerduty"` for PagerDuty incident webhook sources (Generic Webhooks v3). Upgrade the provider to this version or later to configure PagerDuty sources.
* resource/vibeoncall_alert_route, resource/vibeoncall_maintenance_window: Accept `pagerduty` in provider conditions.

NOTES:

* Sync the bundled OpenAPI specification with the production API, which now also lists the schedule timeline and page history endpoints. No resource or data source uses them yet.

## 0.1.2 (November 25, 2026)

NOTES:

* Sync the bundled OpenAPI specification with the production API's incident custom-field schema. Terraform resources and data sources behave the same as in `0.1.1`.

## 0.1.1 (November 24, 2026)

ENHANCEMENTS:

* resource/vibeoncall_alert_source: Configure email deduplication with a string template using subject, sender, and body variables. Omit or use null for the provider default; an empty string disables matching. Removing a template restores the default.
* resource/vibeoncall_alert_source: Accept `type = "jira"` for Jira Cloud webhook sources. Upgrade the provider to this version or later to configure Jira sources.
* resource/vibeoncall_alert_route, resource/vibeoncall_maintenance_window: Accept `jira` in provider conditions.
* resource/vibeoncall_schedule: Add `hand_off_time` to `weekly` and `weekly_windows` to hand off at a set time on `hand_off_day` instead of at 00:00.

NOTES:

* resource/vibeoncall_schedule: Upgrade from 0.1.0 if anyone sets handoff times in the web app. Version 0.1.0 doesn't know `hand_off_time`, so whenever it updates a weekly rotation, it resets that rotation's handoff time to 00:00 without showing it in the plan. From this version, the plan shows a time set in the web app as a change, and applying without `hand_off_time` resets it to 00:00. Set `hand_off_time` to keep it.
* resource/vibeoncall_team_membership, resource/vibeoncall_team: Removing a member who is still in one of the team's schedule rotations, upcoming overrides, escalation policy tiers or alert routes now fails with an error that lists each of them, instead of leaving the member paged there.
  * With `vibeoncall_team_membership`, reference the member as `vibeoncall_team_membership.<name>.user_id` with `create_before_destroy`, as `participant_ids` on `vibeoncall_schedule` and `user_ids` on `vibeoncall_escalation_policy` and `vibeoncall_alert_route` describe, so Terraform takes them out of those first.
  * With `members` on `vibeoncall_team`, Terraform updates the team before what references it, so `create_before_destroy` doesn't help: take the member out of the schedule, policy or route in an earlier apply, or manage members with `vibeoncall_team_membership`.

## 0.1.0 (November 17, 2026)

FEATURES:

* **New Resource:** `vibeoncall_team`
* **New Resource:** `vibeoncall_team_membership`
* **New Resource:** `vibeoncall_escalation_policy`
* **New Resource:** `vibeoncall_team_default_escalation_policy`
* **New Resource:** `vibeoncall_schedule`
* **New Resource:** `vibeoncall_service`
* **New Resource:** `vibeoncall_maintenance_window`
* **New Resource:** `vibeoncall_alert_source`
* **New Resource:** `vibeoncall_alert_route`
* **New Data Source:** `vibeoncall_member`
* **New Data Source:** `vibeoncall_team`
* **New Data Source:** `vibeoncall_label`
* **New Data Source:** `vibeoncall_chat_channel`
* **New Data Source:** `vibeoncall_schedule`
