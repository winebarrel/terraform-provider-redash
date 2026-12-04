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

func TestAccUser_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProviderFactories: testAccProviderFactories,
		PreCheck:          func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				Config: testAccUserConfigBasic,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("redash_user.my_user", "name", "John Smith"),
					resource.TestCheckResourceAttr("redash_user.my_user", "email", "jhons@my.example.com"),
				),
			},
			{
				Config: testAccUserConfigBasic2,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("redash_user.my_user", "name", "Dave Smith"),
					resource.TestCheckResourceAttr("redash_user.my_user", "email", "dhons@my.example.com"),
				),
			},
		},
	})
}

const testAccUserConfigBasic = `
resource "redash_user" "my_user" {
	name  = "John Smith"
	email = "jhons@my.example.com"
}
`

const testAccUserConfigBasic2 = `
resource "redash_user" "my_user" {
	name  = "Dave Smith"
	email = "dhons@my.example.com"
}
`

func TestAccUser_disableOnDestroy(t *testing.T) {
	var id string

	resource.Test(t, resource.TestCase{
		ProviderFactories: testAccProviderFactories,
		PreCheck:          func() { testAccPreCheck(t) },
		CheckDestroy: func(s *terraform.State) error {
			userID, err := strconv.Atoi(id)
			if err != nil {
				return err
			}

			client, err := redashgo.NewClient(testAccRedashURL, testAccRedashAPIKey)
			if err != nil {
				return err
			}

			user, err := client.GetUser(context.Background(), userID)
			if err != nil {
				return err
			}

			if !user.IsDisabled {
				return fmt.Errorf("user %d was not disabled", userID)
			}

			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: testAccUserConfigDisableOnDestroy,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("redash_user.my_user", "disable_on_destroy", "true"),
					func(s *terraform.State) error {
						id = s.RootModule().Resources["redash_user.my_user"].Primary.ID
						return nil
					},
				),
			},
		},
	})
}

const testAccUserConfigDisableOnDestroy = `
resource "redash_user" "my_user" {
	name               = "Jane Smith"
	email              = "janes@my.example.com"
	disable_on_destroy = true
}
`
