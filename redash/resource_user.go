package redash

import (
	"context"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	redashgo "github.com/winebarrel/redash-go/v2"
)

func resourceUser() *schema.Resource {
	return &schema.Resource{
		CreateContext: createUser,
		ReadContext:   readUser,
		UpdateContext: updateUser,
		DeleteContext: deleteUser,
		Importer: &schema.ResourceImporter{
			StateContext: importUser,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"email": {
				Type:     schema.TypeString,
				Required: true,
			},
			"disable_on_destroy": {
				Description: "Disable the user on destroy instead of deleting it. Redash refuses to delete a user who has already logged in, so destroy fails for such users unless this is set.",
				Type:        schema.TypeBool,
				Optional:    true,
			},
		},
	}
}

func createUser(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	client := meta.(*providerMeta).client

	input := &redashgo.CreateUsersInput{
		Name:  d.Get("name").(string),
		Email: d.Get("email").(string),
	}

	user, err := client.CreateUser(ctx, input)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(strconv.Itoa(user.ID))

	return readUser(ctx, d, meta)
}

func readUser(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	err := readUser0(ctx, d, meta)
	if err != nil {
		// Deleted outside Terraform.
		if strings.Contains(err.Error(), "HTTP status code not OK: 404") {
			d.SetId("")
			return nil
		}

		return diag.FromErr(err)
	}

	return nil
}

func readUser0(ctx context.Context, d *schema.ResourceData, meta any) error {
	id, err := strconv.Atoi(d.Id())
	if err != nil {
		return err
	}

	client := meta.(*providerMeta).client
	user, err := client.GetUser(ctx, id)
	if err != nil {
		return err
	}

	d.Set("name", user.Name)   //nolint:errcheck
	d.Set("email", user.Email) //nolint:errcheck

	return nil
}

func updateUser(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// disable_on_destroy only takes effect on destroy.
	if !d.HasChangesExcept("disable_on_destroy") {
		return nil
	}

	id, _ := strconv.Atoi(d.Id())
	client := meta.(*providerMeta).client

	input := &redashgo.UpdateUserInput{
		Name:  d.Get("name").(string),
		Email: d.Get("email").(string),
	}

	_, err := client.UpdateUser(ctx, id, input)
	if err != nil {
		return diag.FromErr(err)
	}

	return nil
}

func deleteUser(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	id, _ := strconv.Atoi(d.Id())
	client := meta.(*providerMeta).client

	var err error
	if d.Get("disable_on_destroy").(bool) {
		_, err = client.DisableUser(ctx, id)
	} else {
		err = client.DeleteUser(ctx, id)
	}
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	return nil
}

func importUser(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
	err := readUser0(ctx, d, meta)
	if err != nil {
		return nil, err
	}

	return []*schema.ResourceData{d}, nil
}
