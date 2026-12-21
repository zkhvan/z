package rex

import (
	"github.com/spf13/cobra"

	"github.com/zkhvan/z/pkg/cmd/rex/popup"
	"github.com/zkhvan/z/pkg/cmd/rex/session"
	"github.com/zkhvan/z/pkg/cmdutil"
)

func NewCmdRex(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rex",
		Short: "Manage local Rex workspaces",
	}

	cmd.AddCommand(session.NewCmdSession(f))
	cmd.AddCommand(popup.NewCmdPopup(f))

	return cmd
}
