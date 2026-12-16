resource "vibeoncall_maintenance_template" "deploy" {
  name        = "Deployment alerts"
  description = "Silence monitoring alerts during scheduled deployments."
  team_id     = vibeoncall_team.sre.id

  condition_groups = [{
    operator   = "AND"
    conditions = [{ provider = { providers = ["datadog", "grafana"] } }]
  }]
}
