package js

import "testing"

// Blob's constructor, size, type, slice, text, arrayBuffer and bytes are
// Chrome 159's (Blob::Create, core/fileapi/blob.cc:148 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :154 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; PopulateBlobData :181 / :187;
// ClampSliceOffsets :210 / :216; slice :234 / :240; text :287 / :293;
// arrayBuffer :299 / :305; bytes :311 / :317; NormalizeType :346 / :361).
func TestBlob(t *testing.T) { runChrome159Scenario(t, "blob") }
