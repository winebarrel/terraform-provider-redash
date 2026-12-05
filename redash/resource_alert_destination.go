package redash

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	redashgo "github.com/winebarrel/redash-go/v2"
)

func resourceAlertDestination() *schema.Resource {
	return &schema.Resource{
		CreateContext: createAlertDestination,
		ReadContext:   readAlertDestination,
		UpdateContext: updateAlertDestination,
		DeleteContext: deleteAlertDestination,
		Importer: &schema.ResourceImporter{
			StateContext: importAlertDestination,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:     schema.TypeString,
				Required: true,
			},
			"type": {
				Type:     schema.TypeString,
				Required: true,
				ForceNew: true,
			},
			"options": {
				Description:   "Alert Destination options (JSON string). Use `jsonencode()`. Stored in Terraform state. Conflicts with `options_wo` and `options_wo_version`.",
				Type:          schema.TypeString,
				Optional:      true,
				ConflictsWith: []string{"options_wo", "options_wo_version"},
			},
			"options_wo": {
				Description:   "Alert Destination options (JSON string) that are not stored in Terraform state. Use `jsonencode()`. Use this instead of `options` when the JSON contains credentials (e.g. a Slack webhook URL). Conflicts with `options`. Pair with `options_wo_version`. Changing this value alone does not update the destination; increment `options_wo_version` to apply it. Redash does not return secret values, so they are not refreshed into state.",
				Type:          schema.TypeString,
				Optional:      true,
				WriteOnly:     true,
				Sensitive:     true,
				RequiredWith:  []string{"options_wo_version"},
				ConflictsWith: []string{"options"},
			},
			"options_wo_version": {
				Description:   "Version of `options_wo`, stored in Terraform state. Increment this when `options_wo` should be applied. Required with `options_wo`. Conflicts with `options`.",
				Type:          schema.TypeInt,
				Optional:      true,
				RequiredWith:  []string{"options_wo"},
				ConflictsWith: []string{"options"},
			},
		},
	}
}

func createAlertDestination(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	client := meta.(*providerMeta).client

	input := &redashgo.CreateDestinationInput{
		Name: d.Get("name").(string),
		Type: d.Get("type").(string),
	}

	options, ok, diags := dataSourceOptions(d)
	if diags.HasError() {
		return diags
	}
	if ok {
		input.Options = options
	}

	dest, err := client.CreateDestination(ctx, input)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(strconv.Itoa(dest.ID))

	return readAlertDestination(ctx, d, meta)
}

func readAlertDestination(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	// Refresh does not include write-only values. When options is unset, leave
	// it unset so options_wo is not copied from the API into state.
	_, storeOptions := d.GetOk("options")

	err := readAlertDestination0(ctx, d, meta, storeOptions)
	if err != nil {
		// Redash answers GET /api/destinations/:id with 500, not 404, for a
		// deleted destination, so check the list before dropping it.
		if gone, listErr := alertDestinationGone(ctx, d, meta); listErr == nil && gone {
			d.SetId("")
			return nil
		}

		return diag.FromErr(err)
	}

	return nil
}

func readAlertDestination0(ctx context.Context, d *schema.ResourceData, meta any, storeOptions bool) error {
	id, err := strconv.Atoi(d.Id())
	if err != nil {
		return err
	}

	client := meta.(*providerMeta).client
	dest, err := client.GetDestination(ctx, id)
	if err != nil {
		return err
	}

	d.Set("name", dest.Name) //nolint:errcheck
	d.Set("type", dest.Type) //nolint:errcheck

	if !storeOptions {
		return nil
	}

	// The API masks secret values with a placeholder. Writing the placeholder
	// to the state would cause permanent drift against the configuration, so
	// keep the values already in the state for masked keys.
	if v, ok := d.GetOk("options"); ok {
		stateOptions := map[string]any{}

		if err := json.Unmarshal([]byte(v.(string)), &stateOptions); err == nil {
			for key, value := range dest.Options {
				if value == secretPlaceholder {
					if stateValue, ok := stateOptions[key]; ok {
						dest.Options[key] = stateValue
					}
				}
			}
		}
	}

	options, err := json.Marshal(dest.Options)
	if err != nil {
		return err
	}

	d.Set("options", string(options)) //nolint:errcheck

	return nil
}

func updateAlertDestination(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	id, _ := strconv.Atoi(d.Id())
	client := meta.(*providerMeta).client

	input := &redashgo.UpdateDestinationInput{
		Name: d.Get("name").(string),
		Type: d.Get("type").(string),
	}

	// Send options_wo whenever it is configured, as redash_data_source does.
	// options_wo itself never shows a plan diff; options_wo_version is the
	// stored trigger for applying a new value.
	options, ok, diags := dataSourceOptions(d)
	if diags.HasError() {
		return diags
	}

	if !ok {
		// Redash requires options on update. When neither options nor
		// options_wo is configured, send back the current options. The API
		// keeps the stored secret when it receives the masked placeholder.
		dest, err := client.GetDestination(ctx, id)
		if err != nil {
			return diag.FromErr(err)
		}

		options = dest.Options
	}

	input.Options = options

	_, err := client.UpdateDestination(ctx, id, input)
	if err != nil {
		return diag.FromErr(err)
	}

	return readAlertDestination(ctx, d, meta)
}

func deleteAlertDestination(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
	id, _ := strconv.Atoi(d.Id())
	client := meta.(*providerMeta).client

	err := client.DeleteDestination(ctx, id)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId("")

	return nil
}

func importAlertDestination(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
	// Import records the API options, including masked secrets.
	err := readAlertDestination0(ctx, d, meta, true)
	if err != nil {
		return nil, err
	}

	return []*schema.ResourceData{d}, nil
}

func alertDestinationGone(ctx context.Context, d *schema.ResourceData, meta any) (bool, error) {
	id, err := strconv.Atoi(d.Id())
	if err != nil {
		return false, err
	}

	client := meta.(*providerMeta).client
	dests, err := client.ListDestinations(ctx)
	if err != nil {
		return false, err
	}

	for _, dest := range dests {
		if dest.ID == id {
			return false, nil
		}
	}

	return true, nil
}
