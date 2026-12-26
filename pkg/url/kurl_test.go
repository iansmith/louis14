package url

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

// NewKURL and NewKURLWithBase give, for every parse case of
// testdata/kurl_chrome159.json, the URL Chrome 159's new URL(url[, base])
// gives, and no valid URL where that throws. The origin is not a KURL's to
// tell (SecurityOrigin's), and the table's setter cases go through script's
// URL class: pkg/js's TestURLMatchesChrome159 checks both.
func TestKURLMatchesChrome159(t *testing.T) {
	data, err := os.ReadFile("testdata/kurl_chrome159.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Parse []struct {
			URL   string
			Base  *string
			Want  map[string]string
			Error string
		}
	}
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Parse) == 0 {
		t.Fatal("no parse cases")
	}
	for _, c := range table.Parse {
		what, u := strconv.Quote(c.URL), KURL{}
		if c.Base == nil {
			u = NewKURL(c.URL)
		} else {
			what += " against " + strconv.Quote(*c.Base)
			if base := NewKURL(*c.Base); base.IsValid() {
				u = NewKURLWithBase(base, c.URL)
			}
		}
		if c.Error != "" {
			if u.IsValid() {
				t.Errorf("%s: valid, %q; Chrome 159 throws", what, u.GetString())
			}
			continue
		}
		if !u.IsValid() {
			t.Errorf("%s: not valid (%q); Chrome 159 has %q", what, u.GetString(), c.Want["href"])
			continue
		}
		host, port := u.Host(), ""
		if u.HasPort() {
			port = strconv.Itoa(int(u.Port()))
			host += ":" + port
		}
		for name, got := range map[string]string{
			"href":     u.GetString(),
			"protocol": u.Protocol() + ":",
			"username": u.User(),
			"password": u.Pass(),
			"host":     host,
			"hostname": u.Host(),
			"port":     port,
			"pathname": u.GetPath(),
			"search":   u.QueryWithLeadingQuestionMark(),
			"hash":     u.FragmentIdentifierWithLeadingNumberSign(),
		} {
			if want := c.Want[name]; got != want {
				t.Errorf("%s: %s = %q, Chrome 159 has %q", what, name, got, want)
			}
		}
	}
}
