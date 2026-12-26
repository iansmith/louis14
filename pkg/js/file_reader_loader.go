package js

// fileReaderClient is what a fileReaderLoader reports to: Blink's
// FileReaderClient (core/fileapi/file_reader_client.h @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). DidReceiveData is not ported
// (didFinishLoading is given the data, as FileReaderAccumulator gathers
// it), nor DidFail: reading bytes held in memory cannot fail.
type fileReaderClient interface {
	// didStartLoading tells the client that loading started.
	didStartLoading()
	// didFinishLoading tells the client that loading ended, with the
	// blob's bytes.
	didFinishLoading(data []byte)
}

// fileReaderLoader reads a blob's bytes for a client in tasks of the page:
// Blink's FileReaderLoader (core/fileapi/file_reader_loader.h and .cc at
// the same lines of both SHAs), which is told the size and then the data by
// the browser's blob registry over mojo, each in a task of the file reading
// task runner.
type fileReaderLoader struct {
	engine *Engine
	client fileReaderClient
	// task is the loader's next step, canceled by cancel.
	task *postedTask

	bytesLoaded, totalBytes int
	finishedLoading         bool
}

// start mirrors FileReaderLoader::Start (file_reader_loader.cc:70): the
// client hears that loading started in one task
// (FileReaderLoader::OnCalculatedSize, :154) and that it finished in a
// later one (OnComplete, :178, and OnFinishLoading, :148).
func (l *fileReaderLoader) start(data []byte) {
	l.task = l.engine.postTask(func() {
		l.totalBytes = len(data)
		l.task = l.engine.postTask(func() {
			l.task = nil
			l.bytesLoaded = len(data)
			l.finishedLoading = true
			l.client.didFinishLoading(data)
		})
		l.client.didStartLoading()
	})
}

// cancel mirrors FileReaderLoader::Cancel (file_reader_loader.cc:126): the
// client hears nothing more.
func (l *fileReaderLoader) cancel() {
	cancelPostedTask(&l.task)
}
