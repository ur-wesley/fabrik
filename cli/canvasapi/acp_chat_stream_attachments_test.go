package canvasapi

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
)

func encodeTestPNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			// High-frequency pattern so PNG compression stays large.
			img.Set(x, y, color.RGBA{
				R: uint8((x*31 + y*17) % 256),
				G: uint8((x*67 + y*41) % 256),
				B: uint8((x*97 + y*71) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&buf, img))
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestParseAndCompactKeepsSmallImageData(t *testing.T) {
	small := encodeTestPNG(t, 16, 16)
	require.Less(t, len(small), maxCompactImageBytes)
	in, err := json.Marshal([]canvasacp.Attachment{{
		ID: "a1", Name: "small.png", MimeType: "image/png", Kind: "image",
		DataBase64: small, Size: 1234,
	}})
	require.NoError(t, err)

	full, persistedJSON, err := parseAndCompactAttachments(string(in))
	require.NoError(t, err)
	require.Len(t, full, 1)
	assert.Equal(t, small, full[0].DataBase64, "provider copy keeps full data")

	var meta []canvasacp.Attachment
	require.NoError(t, json.Unmarshal([]byte(persistedJSON), &meta))
	require.Len(t, meta, 1)
	assert.Equal(t, small, meta[0].DataBase64, "small image keeps inline data")
	assert.Empty(t, meta[0].TextContent)
}

func TestParseAndCompactThumbnailsLargeImage(t *testing.T) {
	large := encodeTestPNG(t, 1000, 1000)
	require.Greater(t, len(large), maxCompactImageBytes, "fixture must exceed compaction threshold")
	in, err := json.Marshal([]canvasacp.Attachment{{
		ID: "a2", Name: "shot.png", MimeType: "image/png", Kind: "image",
		DataBase64: large, Size: int64(len(large)),
	}})
	require.NoError(t, err)

	full, persistedJSON, err := parseAndCompactAttachments(string(in))
	require.NoError(t, err)
	require.Len(t, full, 1)
	assert.Equal(t, large, full[0].DataBase64, "provider copy keeps original full-res data")

	var meta []canvasacp.Attachment
	require.NoError(t, json.Unmarshal([]byte(persistedJSON), &meta))
	require.Len(t, meta, 1)
	require.NotEmpty(t, meta[0].DataBase64, "large image persists a thumbnail instead of dropping data")
	assert.LessOrEqual(t, len(meta[0].DataBase64), maxCompactImageBytes)
	assert.Less(t, len(meta[0].DataBase64), len(large))
	assert.Equal(t, "image/jpeg", meta[0].MimeType)

	raw, err := base64.StdEncoding.DecodeString(meta[0].DataBase64)
	require.NoError(t, err)
	thumb, _, err := image.Decode(bytes.NewReader(raw))
	require.NoError(t, err)
	b := thumb.Bounds()
	assert.LessOrEqual(t, b.Dx(), 320)
	assert.LessOrEqual(t, b.Dy(), 320)
}

func TestParseAndCompactDropsNonImageData(t *testing.T) {
	in, err := json.Marshal([]canvasacp.Attachment{{
		ID: "a3", Name: "notes.bin", MimeType: "application/octet-stream", Kind: "file",
		DataBase64: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1, 2, 3}, 1000)),
		Size:       3000,
	}})
	require.NoError(t, err)

	_, persistedJSON, err := parseAndCompactAttachments(string(in))
	require.NoError(t, err)
	var meta []canvasacp.Attachment
	require.NoError(t, json.Unmarshal([]byte(persistedJSON), &meta))
	require.Len(t, meta, 1)
	assert.Empty(t, meta[0].DataBase64)
}

func TestParseAndCompactRejectsInvalidJSON(t *testing.T) {
	_, _, err := parseAndCompactAttachments("{bad")
	require.Error(t, err)
}
