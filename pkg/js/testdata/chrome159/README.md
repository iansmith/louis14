Each `NAME.js` is a script that calls `log(s)`; `NAME.txt` is the log Chrome 159
(Chromium feb46ee808abee961e9321277b70b55697d3f8ad, headless shell, the page
loaded from a `file:` URL with `--allow-file-access-from-files`) wrote for it,
its entries joined with `;`. `chrome159_scenario_test.go` runs each script in a
document whose URL is a `file:` URL and compares the log.
