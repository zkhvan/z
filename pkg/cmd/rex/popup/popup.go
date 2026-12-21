package popup

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/zkhvan/z/pkg/cmdutil"
	"github.com/zkhvan/z/pkg/rex"
)

func NewCmdPopup(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{Use: "popup", Short: "Manage persistent terminals in the current Rex session"}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List popup names, including minimized popups",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			service, err := rex.NewPopupService(f.Config)
			if err != nil {
				return err
			}
			names, err := service.ListPopups(cmd.Context())
			if err != nil {
				return err
			}
			for _, name := range names {
				fmt.Fprintln(f.IOStreams.Out, name)
			}
			return nil
		},
	}, &cobra.Command{
		Use:   "use [NAME [-- COMMAND [ARG...]]]",
		Short: "Launch interactively or toggle a named popup; run COMMAND only on creation",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) <= 1 && cmd.ArgsLenAtDash() == -1 {
				return nil
			}
			if len(args) < 2 || cmd.ArgsLenAtDash() != 1 || args[1] == "" {
				return fmt.Errorf("expected NAME or NAME -- COMMAND [ARG...]")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := rex.NewPopupService(f.Config)
			if err != nil {
				return err
			}
			if len(args) == 0 {
				return launch(cmd.Context(), service)
			}
			return service.UsePopup(cmd.Context(), args[0], args[1:])
		},
	}, &cobra.Command{
		Use:   "kill NAME",
		Short: "Close a popup and terminate its program without prompting",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			service, err := rex.NewPopupService(f.Config)
			if err != nil {
				return err
			}
			return service.KillPopup(cmd.Context(), args[0])
		},
	})
	return cmd
}
