// Setting location.href to the document's URL is a navigation within the
// document only when the URL has a fragment: without one the frame starts a
// load, and location is unchanged until it commits. Chrome 159 ran this from
// the page's load event; window.stop() ends the load the script starts.
var name = location.pathname.split("/").pop();
location.href = name + "#q";
log(location.hash);
location.href = location.href;
log(location.hash);
location.href = "#";
log(location.hash + "," + location.href.endsWith(name + "#"));
location.href = name + "#r";
log(location.hash);
location.href = name;
log(location.hash + "," + location.href.endsWith(name + "#r"));
location.href = "";
log(location.hash + "," + location.href.endsWith(name + "#r"));
location.href = name + "?";
log(location.hash + "," + location.search + "," + location.href.endsWith(name + "#r"));
if (window.stop) window.stop();
