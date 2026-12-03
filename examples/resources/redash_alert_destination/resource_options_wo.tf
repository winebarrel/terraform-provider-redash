resource "redash_alert_destination" "slack" {
  name = "slack"
  type = "slack"
  # options_wo is not stored in Terraform state.
  options_wo = jsonencode({
    url      = "https://example.com/slack-webhook"
    username = "Redash"
    channel  = "#alerts"
  })
  # Stored in state. Increment this to recreate with a new options_wo value.
  options_wo_version = 1
}
