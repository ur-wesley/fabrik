package main

import (
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/internal/clierr"
)

func newTeamCmd() *cobra.Command {
	root := &cobra.Command{Use: "team", Short: "Teammate agents, squads and skills"}
	root.AddCommand(newTeamAgentCmd(), newTeamSquadCmd(), newTeamSkillCmd())
	return root
}

func teamWantsJSON(cmd *cobra.Command) bool {
	for c := cmd; c != nil; c = c.Parent() {
		if f := c.PersistentFlags().Lookup("json"); f != nil {
			if v, err := c.PersistentFlags().GetBool("json"); err == nil && v {
				return true
			}
		}
		if f := c.Flags().Lookup("json"); f != nil {
			if v, err := c.Flags().GetBool("json"); err == nil && v {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// agent
// ---------------------------------------------------------------------------

func newTeamAgentCmd() *cobra.Command {
	root := &cobra.Command{Use: "agent", Short: "Teammate agents"}
	root.PersistentFlags().Bool("json", false, "machine-readable output")
	root.AddCommand(
		newTeamAgentListCmd(), newTeamAgentShowCmd(), newTeamAgentCreateCmd(),
		newTeamAgentUpdateCmd(), newTeamAgentDuplicateCmd(), newTeamAgentArchiveCmd(),
		newTeamAgentRestoreCmd(),
	)
	return root
}

func newTeamAgentListCmd() *cobra.Command {
	var archived bool
	cmd := &cobra.Command{
		Use: "list", Short: "List agents",
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := canvasapi.ListTeamAgents(cmd.Context(), archived)
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(list)
			}
			for _, a := range list {
				writeOut(cmd, "%s  %s  %s\n", a.ID, a.Slug, a.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&archived, "archived", false, "include archived")
	return cmd
}

func newTeamAgentShowCmd() *cobra.Command {
	return &cobra.Command{
		Use: "show [id-or-slug]", Short: "Show one agent", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasapi.GetTeamAgent(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s  %s  %s\n", a.ID, a.Slug, a.Name)
			return nil
		},
	}
}

// teamCreated is one created team row plus the fields the CLI prints for it.
type teamCreated struct {
	row  any
	id   string
	slug string
}

// teamCreateSpec describes one `team <entity> create` command: its one-line
// help, the usage it prints when --slug is missing, the --slug help, and how it
// creates the row.
type teamCreateSpec struct {
	create   func(cmd *cobra.Command, slug string) (teamCreated, error)
	short    string
	usage    string
	slugHelp string
}

// newTeamCreateCmd builds the shared shape of `team agent create` and
// `team squad create`: a slug-gated create call that prints either JSON or the
// new row's id and slug. Each command adds its own flags to the result.
func newTeamCreateCmd(spec teamCreateSpec) *cobra.Command {
	var slug string
	cmd := &cobra.Command{
		Use:   "create",
		Short: spec.short,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(slug) == "" {
				return clierr.Usage(spec.usage)
			}
			created, err := spec.create(cmd, slug)
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(created.row)
			}
			writeOut(cmd, "%s  %s\n", created.id, created.slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", spec.slugHelp)
	return cmd
}

func newTeamAgentCreateCmd() *cobra.Command {
	var in canvasapi.TeamAgentInput
	cmd := newTeamCreateCmd(teamCreateSpec{
		short:    "Create an agent",
		usage:    "fabrik: usage: fabrik team agent create --slug S [--name N]",
		slugHelp: "agent slug",
		create: func(cmd *cobra.Command, slug string) (teamCreated, error) {
			in.Slug = slug
			a, err := canvasapi.CreateTeamAgent(cmd.Context(), in)
			if err != nil {
				return teamCreated{}, err
			}
			return teamCreated{row: a, id: a.ID, slug: a.Slug}, nil
		},
	})
	flags := cmd.Flags()
	flags.StringVar(&in.Name, "name", "", "display name")
	flags.StringVar(&in.Role, "role", "teammate", "teammate|lead|system")
	flags.StringVar(&in.Provider, "provider", "", "provider")
	flags.StringVar(&in.Model, "model", "", "model")
	return cmd
}

func newTeamAgentUpdateCmd() *cobra.Command {
	var name, role, provider, model string
	cmd := &cobra.Command{
		Use: "update [id]", Short: "Update an agent", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasapi.UpdateTeamAgent(cmd.Context(), args[0], canvasapi.TeamAgentInput{
				Name: name, Role: role, Provider: provider, Model: model,
			})
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s  %s\n", a.ID, a.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "display name")
	cmd.Flags().StringVar(&role, "role", "", "role")
	cmd.Flags().StringVar(&provider, "provider", "", "provider")
	cmd.Flags().StringVar(&model, "model", "", "model")
	return cmd
}

func newTeamAgentDuplicateCmd() *cobra.Command {
	var slug string
	cmd := &cobra.Command{
		Use: "duplicate [id]", Short: "Duplicate an agent", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(slug) == "" {
				return clierr.Usage("fabrik: usage: fabrik team agent duplicate [id] --slug NEW")
			}
			a, err := canvasapi.DuplicateTeamAgent(cmd.Context(), args[0], slug)
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s  %s\n", a.ID, a.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "new slug")
	return cmd
}

func newTeamAgentArchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use: "archive [id]", Short: "Archive an agent", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasapi.ArchiveTeamAgent(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s archived\n", a.ID)
			return nil
		},
	}
}

func newTeamAgentRestoreCmd() *cobra.Command {
	return &cobra.Command{
		Use: "restore [id]", Short: "Restore an agent", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := canvasapi.RestoreTeamAgent(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
			}
			writeOut(cmd, "%s restored\n", a.ID)
			return nil
		},
	}
}

// ---------------------------------------------------------------------------
// squad
// ---------------------------------------------------------------------------

func newTeamSquadCmd() *cobra.Command {
	root := &cobra.Command{Use: "squad", Short: "Squads"}
	root.PersistentFlags().Bool("json", false, "machine-readable output")
	root.AddCommand(
		newTeamSquadListCmd(), newTeamSquadShowCmd(), newTeamSquadCreateCmd(),
		newTeamSquadUpdateCmd(), newTeamSquadArchiveCmd(), newTeamSquadMemberCmd(),
		newTeamSquadMemberAddCmd(), newTeamSquadMemberRmCmd(),
		newTeamSquadBriefsCmd(), newTeamSquadActivityCmd(),
	)
	return root
}

func newTeamSquadMemberCmd() *cobra.Command {
	root := &cobra.Command{Use: "member", Short: "Squad members"}
	add := newTeamSquadMemberAddCmd()
	add.Use = "add [squad] [member-id]"
	rm := newTeamSquadMemberRmCmd()
	rm.Use = "rm [squad] [member-id]"
	root.AddCommand(add, rm)
	return root
}

func newTeamSquadListCmd() *cobra.Command {
	var archived bool
	cmd := &cobra.Command{
		Use: "list", Short: "List squads",
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := canvasapi.ListTeamSquads(cmd.Context(), archived)
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(list)
			}
			for _, s := range list {
				writeOut(cmd, "%s  %s  %s\n", s.ID, s.Slug, s.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&archived, "archived", false, "include archived")
	return cmd
}

func newTeamSquadShowCmd() *cobra.Command {
	return &cobra.Command{
		Use: "show [id-or-slug]", Short: "Show one squad", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := canvasapi.GetTeamSquad(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
			}
			writeOut(cmd, "%s  %s  lead=%s mode=%s\n", s.ID, s.Slug, s.LeaderID, s.HandoffMode)
			return nil
		},
	}
}

func newTeamSquadCreateCmd() *cobra.Command {
	var in canvasapi.TeamSquadInput
	cmd := newTeamCreateCmd(teamCreateSpec{
		short:    "Create a squad",
		usage:    "fabrik: usage: fabrik team squad create --slug S [--leader ID] [--mode leader|direct]",
		slugHelp: "squad slug",
		create: func(cmd *cobra.Command, slug string) (teamCreated, error) {
			in.Slug = slug
			sq, err := canvasapi.CreateTeamSquad(cmd.Context(), in)
			if err != nil {
				return teamCreated{}, err
			}
			return teamCreated{row: sq, id: sq.ID, slug: sq.Slug}, nil
		},
	})
	flags := cmd.Flags()
	flags.StringVar(&in.LeaderID, "leader", "", "leader agent id or slug")
	flags.StringVar(&in.HandoffMode, "mode", "leader", "leader|direct")
	flags.StringVar(&in.Instructions, "instructions", "", "squad instructions")
	return cmd
}

func newTeamSquadUpdateCmd() *cobra.Command {
	var name, mode, instructions, leader string
	cmd := &cobra.Command{
		Use: "update [id]", Short: "Update a squad", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(leader) != "" {
				s, err := canvasapi.SetTeamSquadLeader(cmd.Context(), args[0], leader)
				if err != nil {
					return err
				}
				if teamWantsJSON(cmd) {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
				}
				writeOut(cmd, "%s  lead=%s\n", s.ID, s.LeaderID)
				return nil
			}
			s, err := canvasapi.UpdateTeamSquad(cmd.Context(), args[0], canvasapi.TeamSquadInput{
				Name: name, HandoffMode: mode, Instructions: instructions,
			})
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
			}
			writeOut(cmd, "%s  %s\n", s.ID, s.Slug)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "display name")
	cmd.Flags().StringVar(&mode, "mode", "", "leader|direct")
	cmd.Flags().StringVar(&instructions, "instructions", "", "squad instructions")
	cmd.Flags().StringVar(&leader, "leader", "", "reassign lead")
	return cmd
}

func newTeamSquadArchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use: "archive [id]", Short: "Archive a squad", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := canvasapi.ArchiveTeamSquad(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
			}
			writeOut(cmd, "%s archived (former lead %s)\n", s.ID, s.LeaderID)
			return nil
		},
	}
}

func newTeamSquadMemberAddCmd() *cobra.Command {
	var mtype, role string
	cmd := &cobra.Command{
		Use: "member-add [squad] [member-id]", Short: "Add a squad member", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(mtype) == "" {
				mtype = "agent"
			}
			m, err := canvasapi.AddTeamSquadMember(cmd.Context(), args[0], mtype, args[1], role)
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(m)
			}
			writeOut(cmd, "%s added\n", m.MemberID)
			return nil
		},
	}
	cmd.Flags().StringVar(&mtype, "type", "agent", "agent|human")
	cmd.Flags().StringVar(&role, "role", "", "member role")
	return cmd
}

func newTeamSquadMemberRmCmd() *cobra.Command {
	var mtype string
	cmd := &cobra.Command{
		Use: "member-rm [squad] [member-id]", Short: "Remove a squad member", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(mtype) == "" {
				mtype = "agent"
			}
			if err := canvasapi.RemoveTeamSquadMember(cmd.Context(), args[0], mtype, args[1]); err != nil {
				return err
			}
			writeOut(cmd, "%s removed\n", args[1])
			return nil
		},
	}
	cmd.Flags().StringVar(&mtype, "type", "agent", "agent|human")
	return cmd
}

func newTeamSquadBriefsCmd() *cobra.Command {
	return &cobra.Command{
		Use: "briefs [squad]", Short: "Preview leader + member briefs", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			prev, err := canvasapi.PreviewTeamSquadBriefs(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(prev)
			}
			writeOut(cmd, "%s\n", prev.LeaderBrief)
			return nil
		},
	}
}

func newTeamSquadActivityCmd() *cobra.Command {
	var verdict, reason, runID, from, to string
	cmd := &cobra.Command{
		Use: "activity [squad]", Short: "List or record squad activity", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(verdict) != "" {
				sq, err := canvasapi.GetTeamSquad(cmd.Context(), args[0])
				if err != nil {
					return err
				}
				a, err := canvasapi.RecordTeamSquadActivity(cmd.Context(), canvasapi.TeamSquadActivityIn{
					SquadID: sq.ID, Verdict: verdict, Reason: reason, RunID: runID, FromMemberID: from, ToMemberID: to,
				})
				if err != nil {
					return err
				}
				if teamWantsJSON(cmd) {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(a)
				}
				writeOut(cmd, "%s  %s\n", a.ID, a.Verdict)
				return nil
			}
			acts, err := canvasapi.ListTeamSquadActivity(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(acts)
			}
			for _, a := range acts {
				writeOut(cmd, "%s  %s  %s\n", a.ID, a.Verdict, a.Reason)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&verdict, "verdict", "", "record: action|no_action|failed|escalated|handoff")
	cmd.Flags().StringVar(&reason, "reason", "", "reason")
	cmd.Flags().StringVar(&runID, "run-id", "", "run id")
	cmd.Flags().StringVar(&from, "from", "", "from member")
	cmd.Flags().StringVar(&to, "to", "", "to member")
	return cmd
}

// Top-level aliases: `fabrik agent|...`, `fabrik squad|...`, `fabrik skill|...`
// share the same constructors as `fabrik team ...`.
func newAgentCmd() *cobra.Command {
	root := &cobra.Command{Use: "agent", Short: "Teammate agents"}
	root.PersistentFlags().Bool("json", false, "machine-readable output")
	root.AddCommand(
		newTeamAgentListCmd(), newTeamAgentShowCmd(), newTeamAgentCreateCmd(),
		newTeamAgentUpdateCmd(), newTeamAgentDuplicateCmd(), newTeamAgentArchiveCmd(),
		newTeamAgentRestoreCmd(),
	)
	return root
}

func newSquadCmd() *cobra.Command {
	root := &cobra.Command{Use: "squad", Short: "Squads"}
	root.PersistentFlags().Bool("json", false, "machine-readable output")
	root.AddCommand(
		newTeamSquadListCmd(), newTeamSquadShowCmd(), newTeamSquadCreateCmd(),
		newTeamSquadUpdateCmd(), newTeamSquadArchiveCmd(), newTeamSquadMemberCmd(),
		newTeamSquadBriefsCmd(), newTeamSquadActivityCmd(),
	)
	return root
}

func newSkillCmd() *cobra.Command {
	root := &cobra.Command{Use: "skill", Short: "Skills"}
	root.PersistentFlags().Bool("json", false, "machine-readable output")
	root.AddCommand(
		newTeamSkillListCmd(), newTeamSkillShowCmd(), newTeamSkillImportCmd(), newTeamSkillRefreshCmd(),
	)
	return root
}

func newTeamSkillCmd() *cobra.Command {
	root := &cobra.Command{Use: "skill", Short: "Skills"}
	root.PersistentFlags().Bool("json", false, "machine-readable output")
	root.AddCommand(
		newTeamSkillListCmd(), newTeamSkillShowCmd(), newTeamSkillImportCmd(), newTeamSkillRefreshCmd(),
	)
	return root
}

func newTeamSkillListCmd() *cobra.Command {
	return &cobra.Command{
		Use: "list", Short: "List skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			list, err := canvasapi.ListTeamSkills(cmd.Context())
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(list)
			}
			for _, s := range list {
				writeOut(cmd, "%s  %s  %s\n", s.ID, s.Slug, s.Name)
			}
			return nil
		},
	}
}

func newTeamSkillShowCmd() *cobra.Command {
	return &cobra.Command{
		Use: "show [id-or-slug]", Short: "Show one skill", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := canvasapi.GetTeamSkill(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
			}
			writeOut(cmd, "%s  %s\n", s.ID, s.Slug)
			return nil
		},
	}
}

func newTeamSkillImportCmd() *cobra.Command {
	var slug, dir, url string
	cmd := &cobra.Command{
		Use: "import", Short: "Import a skill from a dir or URL",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(slug) == "" {
				return clierr.Usage("fabrik: usage: fabrik team skill import --slug S (--dir D | --url U)")
			}
			ctx := cmd.Context()
			if strings.TrimSpace(dir) != "" {
				s, err := canvasapi.ImportTeamSkillDir(ctx, dir, slug)
				if err != nil {
					return err
				}
				if teamWantsJSON(cmd) {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
				}
				writeOut(cmd, "%s  %s\n", s.ID, s.Slug)
				return nil
			}
			if strings.TrimSpace(url) != "" {
				s, err := canvasapi.ImportTeamSkillURL(ctx, url, slug)
				if err != nil {
					return err
				}
				if teamWantsJSON(cmd) {
					return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
				}
				writeOut(cmd, "%s  %s\n", s.ID, s.Slug)
				return nil
			}
			return clierr.Usage("fabrik: usage: fabrik team skill import --slug S (--dir D | --url U)")
		},
	}
	cmd.Flags().StringVar(&slug, "slug", "", "skill slug")
	cmd.Flags().StringVar(&dir, "dir", "", "local dir")
	cmd.Flags().StringVar(&url, "url", "", "source URL")
	return cmd
}

func newTeamSkillRefreshCmd() *cobra.Command {
	return &cobra.Command{
		Use: "refresh [id-or-slug]", Short: "Refresh a skill from source", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := canvasapi.RefreshTeamSkill(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if teamWantsJSON(cmd) {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(s)
			}
			writeOut(cmd, "%s  %s\n", s.ID, s.Slug)
			return nil
		},
	}
}
