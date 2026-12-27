const text = document.body.appendChild(document.createTextNode("abc"));
function report(f) { try { log(f()) } catch (e) { log(e.name + ": " + e.message) } }
const make = (startContainer, startOffset, endContainer, endOffset) =>
	new StaticRange({startContainer, startOffset, endContainer, endOffset});
report(() => new StaticRange());
report(() => new StaticRange(3));
report(() => new StaticRange({}));
report(() => new StaticRange({startContainer: text, startOffset: 0, endContainer: text}));
report(() => make({}, 0, text, 1));
report(() => StaticRange({}));
const range = make(text, 1, text, 9);
report(() => [range.startContainer === text, range.startOffset, range.endContainer === text, range.endOffset, range.collapsed]);
report(() => String(range));
report(() => make(text, 1, text, 1).collapsed);
report(() => make(text, 1, document.body, 1).collapsed);
report(() => { range.startOffset = 5; return range.startOffset });
report(() => { text.deleteData(0, 3); return range.startOffset });
report(() => make(text, -1, text, "2.7").startOffset);
report(() => make(text, -1, text, "2.7").endOffset);
report(() => make(document, 0, document, 0).startContainer === document);
report(() => getSelection().addRange(range));
report(() => getSelection().rangeCount);
