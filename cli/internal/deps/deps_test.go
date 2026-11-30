package deps

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad(t *testing.T) {
	d, err := Load()
	require.NoError(t, err)
	assert.NotEmpty(t, d.Beads.Tag)
	assert.NotEmpty(t, d.Engram.Tag)
	assert.NotEmpty(t, d.Graphify.Version)
	assert.NotEmpty(t, d.Pi.McpAdapter)
	assert.NotEmpty(t, d.Agents)
	assert.NotEmpty(t, d.Skills)
	assert.NotEmpty(t, d.Subagents)
	// cli-dk8: shared CTA snippet must stay pinned so `fabrik init`
	// installs it (thin: show-shims, full: .fabrik/agents/cta.md).
	assert.Contains(t, d.Subagents, "cta")
	assert.Contains(t, d.Subagents, "plan")
	assert.Contains(t, d.Subagents, "wiki-writer")
	assert.Contains(t, d.Skills, "wiki")
	// six pinned assets per legacy binary tool; five for rtk
	assert.Len(t, d.Beads.Assets, 6)
	assert.Len(t, d.Engram.Assets, 6)
	assert.NotEmpty(t, d.RTK.Tag)
	assert.Equal(t, "rtk", d.RTK.Binary)
	assert.Equal(t, "checksums.txt", d.RTK.ChecksumFile)
	assert.Len(t, d.RTK.Assets, 5)
}

func TestAssetCurrent(t *testing.T) {
	d, err := Load()
	require.NoError(t, err)
	repo, tag, asset, binary, err := Asset(d, "rtk")
	require.NoError(t, err)
	assert.Equal(t, "rtk-ai/rtk", repo)
	assert.NotEmpty(t, tag)
	assert.NotEmpty(t, asset)
	assert.Equal(t, "rtk", binary)
}
