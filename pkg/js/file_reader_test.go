package js

import "testing"

// A FileReader reads a blob in a later task and fires loadstart, progress,
// load and loadend at itself, its result set from the load event on
// (FileReader::ReadInternal, core/fileapi/file_reader.cc:272 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :276 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; result :362 / :366;
// DidStartLoading :386 / :390; DidFinishLoading :405 / :409; FireEvent
// :481 / :483; ToDataURL, core/fileapi/file_reader_data.cc:19 @ both).
func TestFileReader(t *testing.T) { runChrome159Scenario(t, "file_reader") }

// abort() ends a read at once with abort and loadend events, and no loadend
// when a listener started another read (FileReader::abort,
// core/fileapi/file_reader.cc:327 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :331 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFileReaderAbort(t *testing.T) { runChrome159Scenario(t, "file_reader_abort") }
