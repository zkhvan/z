package session

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/zkhvan/z/pkg/cmdutil"
	"github.com/zkhvan/z/pkg/fzf"
	"github.com/zkhvan/z/pkg/rex"
)

func NewCmdSession(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session",
		Short: "Manage Rex sessions",
	}

	cmd.AddCommand(newList(f), newSession(), newUse(), newKill())

	return cmd
}

func newList(f *cmdutil.Factory) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List Rex sessions alphabetically",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			sessions, err := rex.NewService().Sessions(cmd.Context())
			if err != nil {
				return err
			}
			for _, session := range sessions {
				fmt.Fprintln(f.IOStreams.Out, session.Label)
			}
			return nil
		},
	}
}

func newSession() *cobra.Command {
	var name, dir string
	cmd := &cobra.Command{
		Use:   "new --name NAME --dir DIR",
		Short: "Create or reuse a named Rex session and switch to it",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return rex.NewService().OpenSession(cmd.Context(), name, dir)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Exact session label")
	cmd.Flags().StringVar(&dir, "dir", "", "Starting directory for a new session")
	if err := cmdutil.MarkFlagsRequired(cmd, "name", "dir"); err != nil {
		panic(err)
	}
	return cmd
}

func newKill() *cobra.Command {
	var requireCurrent bool
	cmd := &cobra.Command{
		Use:   "kill [NAME|ID]",
		Short: "End a Rex session and all its programs without prompting (default: current session)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var target string
			if len(args) == 1 {
				target = args[0]
			}
			return rex.NewService().KillSession(cmd.Context(), target, requireCurrent)
		},
	}
	cmd.Flags().BoolVar(&requireCurrent, "if-current", false,
		"Recheck the calling pane's session immediately before killing (best effort)")
	return cmd
}

func newUse() *cobra.Command {
	var host string
	var quick bool
	cmd := &cobra.Command{
		Use:   "use [NAME|ID]",
		Short: "Pick a local or remote Rex session, or switch by name or full ID",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			service := rex.NewService()
			if quick {
				if host != "" || len(args) != 0 {
					return errors.New("--quick opens the interactive session picker and takes no target")
				}
				return service.OpenQuickPicker(ctx)
			}
			if host != "" {
				if len(args) != 1 {
					return errors.New("--host requires a full session ID")
				}
				return service.SwitchRemote(ctx, host, args[0])
			}
			if len(args) == 1 {
				session, err := service.ResolveSession(ctx, args[0])
				if err != nil {
					return err
				}
				return service.Switch(ctx, session)
			}

			choice, err := fzf.One(ctx, sessionSource(service), fzf.WithIterator(formatChoice))
			dismissErr := service.DismissQuickPicker(ctx)
			if errors.Is(err, fzf.ErrCanceled) {
				return dismissErr
			}
			if err != nil || dismissErr != nil {
				return errors.Join(err, dismissErr)
			}
			if choice.host != "" {
				return service.SwitchRemote(ctx, choice.host, choice.session.ID)
			}
			return service.Switch(ctx, choice.session)
		},
	}
	cmd.Flags().BoolVar(&quick, "quick", false, "Open the session picker in the local Rex Quick Terminal")
	cmd.Flags().StringVar(&host, "host", "", "Switch by full session ID on a remote Rex host")
	return cmd
}

type sessionChoice struct {
	session     rex.Session
	host, label string
}

func sessionSource(service *rex.Service) fzf.Source[sessionChoice] {
	return func(ctx context.Context, emit func(sessionChoice) bool) error {
		return service.PickerSessions(ctx, func(host string, sessions []rex.Session) bool {
			label := sessionLabels(sessions)
			for _, session := range sessions {
				if !emit(sessionChoice{session: session, host: host, label: label(session)}) {
					return false
				}
			}
			return true
		})
	}
}

func formatChoice(choice sessionChoice, _ int) string {
	label := choice.label
	if choice.host != "" {
		label += "  [" + choice.host + "]"
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, label)
}

func sessionLabels(sessions []rex.Session) func(rex.Session) string {
	counts := make(map[string]int)
	for _, session := range sessions {
		counts[session.Label]++
	}
	return func(session rex.Session) string {
		if counts[session.Label] > 1 {
			return fmt.Sprintf("%s [%s]", session.Label, session.ID[max(0, len(session.ID)-8):])
		}
		return session.Label
	}
}
