package test

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	redashgo "github.com/winebarrel/redash-go/v2"
)

func TestAccAlertDestinations_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProviderFactories: testAccProviderFactories,
		PreCheck:          func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: testAccAlertDestinationConfigBasic,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("redash_alert_destination.my_dest", "name", "my-dest"),
					resource.TestCheckResourceAttr("redash_alert_destination.my_dest", "type", "email"),
					resource.TestCheckResourceAttr("redash_alert_destination.my_dest", "options", `{"addresses":"foo@example.com"}`),
				),
			},
			{
				Config: testAccAlertDestinationConfigBasic2,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("redash_alert_destination.my_dest", "name", "my-dest2"),
					resource.TestCheckResourceAttr("redash_alert_destination.my_dest", "type", "email"),
					resource.TestCheckResourceAttr("redash_alert_destination.my_dest", "options", `{"addresses":"bar@example.com"}`),
				),
			},
		},
	})
}

func TestAccAlertDestination_optionsWriteOnly(t *testing.T) {
	const addr = "redash_alert_destination.my_dest_write_only"
	var id string

	resource.Test(t, resource.TestCase{
		ProviderFactories: testAccProviderFactories,
		PreCheck:          func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: testAccAlertDestinationConfigWriteOnly,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", "my-dest-write-only"),
					resource.TestCheckResourceAttr(addr, "type", "slack"),
					resource.TestCheckResourceAttr(addr, "options_wo_version", "1"),
					testAccCaptureID(addr, &id),
					testAccCheckOptionsNotInState(addr, "supersecret-webhook"),
					testAccCheckAPIAlertDestination(addr, map[string]string{
						"url":      "--------",
						"username": "Redash",
						"channel":  "#alerts",
					}),
				),
			},
			{
				Config:   testAccAlertDestinationConfigWriteOnly,
				PlanOnly: true,
			},
			{
				// Redash does not return options_wo, and import records the API
				// options, so skip the option attributes.
				ResourceName:            addr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"options", "options_wo", "options_wo_version"},
			},
			{
				// A new options_wo value with the same version must not plan a replace.
				Config:   testAccAlertDestinationConfigWriteOnlyUnchangedVersion,
				PlanOnly: true,
			},
			{
				// A new options_wo_version updates the destination in place.
				Config: testAccAlertDestinationConfigWriteOnly2,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "options_wo_version", "2"),
					testAccCheckIDUnchanged(addr, &id),
					testAccCheckOptionsNotInState(addr, "supersecret-webhook", "supersecret-webhook2"),
					testAccCheckAPIAlertDestination(addr, map[string]string{
						"url":      "--------",
						"username": "Redash",
						"channel":  "#alerts2",
					}),
				),
			},
			{
				// Renaming updates the destination in place and keeps the secret.
				Config: testAccAlertDestinationConfigWriteOnly2Renamed,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "name", "my-dest-write-only-renamed"),
					testAccCheckIDUnchanged(addr, &id),
					testAccCheckAPIAlertDestination(addr, map[string]string{
						"url":      "--------",
						"username": "Redash",
						"channel":  "#alerts2",
					}),
				),
			},
		},
	})
}

func TestAccAlertDestination_optionsToWriteOnly(t *testing.T) {
	const addr = "redash_alert_destination.my_dest_migrate"
	var id string

	resource.Test(t, resource.TestCase{
		ProviderFactories: testAccProviderFactories,
		PreCheck:          func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: testAccAlertDestinationConfigMigrateOptions("supersecret-webhook"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "options", `{"channel":"#alerts","url":"https://example.com/slack-webhook/supersecret-webhook","username":"Redash"}`),
					testAccCaptureID(addr, &id),
				),
			},
			{
				// The API masks the webhook URL. The state must keep the
				// configured value, so the same config yields an empty plan.
				Config:   testAccAlertDestinationConfigMigrateOptions("supersecret-webhook"),
				PlanOnly: true,
			},
			{
				// Switching from options to options_wo removes options from the state.
				Config: testAccAlertDestinationConfigMigrateWriteOnly,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "options_wo_version", "1"),
					testAccCheckIDUnchanged(addr, &id),
					testAccCheckOptionsNotInState(addr, "supersecret-webhook", "supersecret-webhook2"),
					testAccCheckAPIAlertDestination(addr, map[string]string{
						"url":      "--------",
						"username": "Redash",
						"channel":  "#alerts2",
					}),
				),
			},
			{
				Config:   testAccAlertDestinationConfigMigrateWriteOnly,
				PlanOnly: true,
			},
			{
				// Switching back to options stores options in the state again.
				Config: testAccAlertDestinationConfigMigrateOptions("supersecret-webhook3"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(addr, "options", `{"channel":"#alerts","url":"https://example.com/slack-webhook/supersecret-webhook3","username":"Redash"}`),
					testAccCheckIDUnchanged(addr, &id),
					testAccCheckAPIAlertDestination(addr, map[string]string{
						"url":     "--------",
						"channel": "#alerts",
					}),
				),
			},
			{
				Config:   testAccAlertDestinationConfigMigrateOptions("supersecret-webhook3"),
				PlanOnly: true,
			},
		},
	})
}

func testAccCaptureID(addr string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("not found: %s", addr)
		}

		*id = rs.Primary.ID

		return nil
	}
}

func testAccCheckIDUnchanged(addr string, id *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("not found: %s", addr)
		}

		if rs.Primary.ID != *id {
			return fmt.Errorf("%s was replaced: id %s -> %s", addr, *id, rs.Primary.ID)
		}

		return nil
	}
}

func testAccCheckAPIAlertDestination(addr string, want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return fmt.Errorf("not found: %s", addr)
		}

		id, err := strconv.Atoi(rs.Primary.ID)
		if err != nil {
			return err
		}

		client, err := redashgo.NewClient(testAccRedashURL, testAccRedashAPIKey)
		if err != nil {
			return err
		}

		dest, err := client.GetDestination(context.Background(), id)
		if err != nil {
			return err
		}

		for key, wantValue := range want {
			got, ok := dest.Options[key]
			if !ok {
				return fmt.Errorf("options.%s missing in %#v", key, dest.Options)
			}
			if fmt.Sprint(got) != wantValue {
				return fmt.Errorf("options.%s = %#v, want %q", key, got, wantValue)
			}
		}

		return nil
	}
}

const testAccAlertDestinationConfigBasic = `
resource "redash_alert_destination" "my_dest" {
  name = "my-dest"
  type = "email"
  options = jsonencode({
    addresses = "foo@example.com"
  })
}
`

const testAccAlertDestinationConfigBasic2 = `
resource "redash_alert_destination" "my_dest" {
  name = "my-dest2"
  type = "email"
  options = jsonencode({
    addresses = "bar@example.com"
  })
}
`

const testAccAlertDestinationConfigWriteOnly = `
resource "redash_alert_destination" "my_dest_write_only" {
  name = "my-dest-write-only"
  type = "slack"
  options_wo = jsonencode({
    url      = "https://example.com/slack-webhook/supersecret-webhook"
    username = "Redash"
    channel  = "#alerts"
  })
  options_wo_version = 1
}
`

const testAccAlertDestinationConfigWriteOnlyUnchangedVersion = `
resource "redash_alert_destination" "my_dest_write_only" {
  name = "my-dest-write-only"
  type = "slack"
  options_wo = jsonencode({
    url      = "https://example.com/slack-webhook/supersecret-webhook2"
    username = "Redash"
    channel  = "#alerts2"
  })
  options_wo_version = 1
}
`

const testAccAlertDestinationConfigWriteOnly2 = `
resource "redash_alert_destination" "my_dest_write_only" {
  name = "my-dest-write-only"
  type = "slack"
  options_wo = jsonencode({
    url      = "https://example.com/slack-webhook/supersecret-webhook2"
    username = "Redash"
    channel  = "#alerts2"
  })
  options_wo_version = 2
}
`

const testAccAlertDestinationConfigWriteOnly2Renamed = `
resource "redash_alert_destination" "my_dest_write_only" {
  name = "my-dest-write-only-renamed"
  type = "slack"
  options_wo = jsonencode({
    url      = "https://example.com/slack-webhook/supersecret-webhook2"
    username = "Redash"
    channel  = "#alerts2"
  })
  options_wo_version = 2
}
`

func testAccAlertDestinationConfigMigrateOptions(webhookSecret string) string {
	return fmt.Sprintf(`
resource "redash_alert_destination" "my_dest_migrate" {
  name = "my-dest-migrate"
  type = "slack"
  options = jsonencode({
    url      = "https://example.com/slack-webhook/%s"
    username = "Redash"
    channel  = "#alerts"
  })
}
`, webhookSecret)
}

const testAccAlertDestinationConfigMigrateWriteOnly = `
resource "redash_alert_destination" "my_dest_migrate" {
  name = "my-dest-migrate"
  type = "slack"
  options_wo = jsonencode({
    url      = "https://example.com/slack-webhook/supersecret-webhook2"
    username = "Redash"
    channel  = "#alerts2"
  })
  options_wo_version = 1
}
`
