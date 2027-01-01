package cmd

import (
	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/aiprice"
	"github.com/uteamup/cli/internal/client"
)

const mediaPriceKey = "inventory.ai-file-analysis"

// approveMediaPrice shows the live price of all files before the first one is uploaded.
func approveMediaPrice(cmd *cobra.Command, api *client.APIClient) func(files int) error {
	return func(files int) error {
		prices, err := aiprice.LoadPrices(cmd.Context(), api)
		if err != nil {
			return err
		}
		credits, err := prices.Credits(mediaPriceKey)
		if err != nil {
			return err
		}
		yes, _ := cmd.Flags().GetBool(aiprice.YesFlag)
		return aiprice.Confirm(cmd.InOrStdin(), cmd.ErrOrStderr(), yes, aiprice.Quote{Credits: credits * files})
	}
}
