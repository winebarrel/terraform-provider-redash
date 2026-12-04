package redash

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
	redash_go "github.com/winebarrel/redash-go/v2"
)

func TestDeleteUser(t *testing.T) {
	tests := []struct {
		name             string
		disableOnDestroy bool
		wantCall         string
	}{
		{
			name:     "deletes by default",
			wantCall: "DELETE /api/users/7",
		},
		{
			name:             "disables when disable_on_destroy is set",
			disableOnDestroy: true,
			wantCall:         "POST /api/users/7/disable",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				mu    sync.Mutex
				calls []string
			)

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				calls = append(calls, r.Method+" "+r.URL.Path)
				mu.Unlock()

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":7,"name":"John Smith","email":"jhons@my.example.com"}`))
			}))
			t.Cleanup(srv.Close)

			client, err := redash_go.NewClient(srv.URL, "test-key")
			require.NoError(t, err)

			d := schema.TestResourceDataRaw(t, resourceUser().Schema, map[string]any{
				"name":               "John Smith",
				"email":              "jhons@my.example.com",
				"disable_on_destroy": tt.disableOnDestroy,
			})
			d.SetId("7")

			diags := deleteUser(context.Background(), d, &providerMeta{client: client})

			require.False(t, diags.HasError())
			require.Empty(t, d.Id())
			require.Equal(t, []string{tt.wantCall}, calls)
		})
	}
}

func TestDeleteUserDisableFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	client, err := redash_go.NewClient(srv.URL, "test-key")
	require.NoError(t, err)

	d := schema.TestResourceDataRaw(t, resourceUser().Schema, map[string]any{
		"name":               "John Smith",
		"email":              "jhons@my.example.com",
		"disable_on_destroy": true,
	})
	d.SetId("7")

	diags := deleteUser(context.Background(), d, &providerMeta{client: client})

	require.True(t, diags.HasError())
	require.Equal(t, "7", d.Id())
}
