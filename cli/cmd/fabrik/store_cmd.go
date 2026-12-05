package main

import (
	"github.com/spf13/cobra"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func openRepoStore(cmd *cobra.Command) (*issuestore.Store, error) {
	root, err := store.RequireRepo(repoStartDir())
	if err != nil {
		return nil, err
	}
	autoImportRepo(cmd)
	return issuestore.Open(cmd.Context(), root)
}

func openSyncStore(cmd *cobra.Command) (*issuestore.Store, error) {
	return openRepoStore(cmd)
}
